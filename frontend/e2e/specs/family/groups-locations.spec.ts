import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin, confirmDialog, enterFamilyViaUi, expectEventually, openFamilyTab } from '../../utils/browser';

const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl2nAAAAABJRU5ErkJggg==',
  'base64',
);

test.describe('小组、地点与户型图', () => {
  test('owner 创建小组、审核成员并删除小组', async ({ page }) => {
    const owner = await api.registerAndLogin('grp_owner');
    const familyName = `E2E 小组家庭 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;

    const member = await api.registerAndLogin('grp_member');
    await api.joinFamilyByCode(member.token, family.invite_code);
    const approveMember = await api.reviewJoinRequest(owner.token, family.id, member.user.id, 'active');
    expect(approveMember.status).toBe(200);

    const groupName = `E2E 小组 ${Date.now()}`;
    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await openFamilyTab(page, 'groups');
    await expect(page.getByRole('heading', { name: '小组' })).toBeVisible();

    await page.getByRole('button', { name: /新建小组/ }).click();
    await page.getByPlaceholder('小组名称').fill(groupName);
    await page.getByPlaceholder('描述（可选）').fill('E2E 小组描述');
    await page.getByRole('button', { name: '创建', exact: true }).click();

    const groupCard = page.locator('.card').filter({ hasText: groupName }).first();
    await expect(groupCard).toBeVisible({ timeout: 10000 });
    const groups = await api.listGroups(owner.token, family.id);
    const group = groups.data.data.find((g: any) => g.name === groupName);
    expect(group).toBeTruthy();

    const join = await api.joinGroup(member.token, family.id, group.id);
    expect([200, 201]).toContain(join.status);
    const pending = await api.listGroupJoinRequests(owner.token, family.id, group.id);
    expect(pending.data.data.some((r: any) => r.user_id === member.user.id && r.status === 'pending')).toBe(true);

    await groupCard.getByRole('button', { name: '管理', exact: true }).click();
    const modal = page.locator('.modal-panel').filter({ hasText: '成员管理' });
    await expect(modal).toBeVisible();
    await modal.getByRole('button', { name: /待审核/ }).click();
    const requestRow = modal.locator('div').filter({ hasText: member.displayName }).last();
    await expect(modal.getByText(member.displayName)).toBeVisible();
    await modal.getByRole('button', { name: '通过', exact: true }).click();

    await expectEventually(
      () => api.listGroupMembers(owner.token, family.id, group.id),
      (res) => res.status === 200 && res.data.data.some((m: any) => m.user_id === member.user.id && m.status === 'active'),
    );
    await expect(modal.getByText(member.displayName)).toBeVisible();
    await modal.locator('button', { hasText: '✕' }).first().click();
    await expect(modal).toBeHidden();

    await groupCard.getByRole('button', { name: '删除', exact: true }).click();
    await page.locator('.modal-overlay .modal-panel').getByRole('button', { name: '确认删除', exact: true }).click();
    await expect(groupCard).toHaveCount(0, { timeout: 10000 });
    const after = await api.listGroups(owner.token, family.id);
    expect(after.data.data.some((g: any) => g.id === group.id)).toBe(false);
  });

  test('UI 上传户型图、关联地点、切换封面并清理', async ({ page }) => {
    const owner = await api.registerAndLogin('loc_owner');
    const familyName = `E2E 地点家庭 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;
    const locationName = `E2E 客厅 ${Date.now()}`;

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await openFamilyTab(page, 'floor-plan');
    await expect(page.getByRole('heading', { name: '户型图' })).toBeVisible();

    await page.getByRole('button', { name: /上传户型图/ }).click();
    await page.locator('input[type="file"]').setInputFiles({
      name: 'plan-1f.png',
      mimeType: 'image/png',
      buffer: PNG_1X1,
    });

    const planModal = page.locator('.modal-overlay .modal-panel');
    await expect(planModal).toBeVisible({ timeout: 10000 });
    const plansAfterUpload = await api.listFloorPlans(owner.token, family.id);
    expect(plansAfterUpload.status).toBe(200);
    expect(plansAfterUpload.data.data.length).toBe(1);
    const plan1 = plansAfterUpload.data.data[0];
    expect(plan1.label).toBe('1F');
    expect(plan1.is_cover).toBe(true);
    await page.keyboard.press('Escape');
    await expect(planModal).toBeHidden();

    const plan2Res = await api.uploadFloorPlan(
      owner.token,
      family.id,
      { name: 'plan-2f.png', mimeType: 'image/png', buffer: PNG_1X1 },
      '2F',
      false,
    );
    expect(plan2Res.status).toBe(201);
    const plan2 = plan2Res.data.data;

    await openFamilyTab(page, 'locations');
    await expect(page.getByRole('heading', { name: '地点管理' })).toBeVisible();
    await page.getByRole('button', { name: /添加地点/ }).click();
    const locationModal = page.locator('.modal-overlay .modal-panel');
    await expect(locationModal).toBeVisible();
    await locationModal.getByPlaceholder('例如：客厅、厨房、学校').fill(locationName);
    await locationModal.locator('select').selectOption(plan1.id);
    await locationModal.getByRole('button', { name: '保存', exact: true }).click();
    await expect(locationModal).toBeHidden();

    const linkedLocationCard = page.locator('.card').filter({ hasText: locationName }).first();
    await expect(linkedLocationCard).toBeVisible();
    const locations = await api.listLocations(owner.token, family.id);
    const livingRoom = locations.data.data.find((l: any) => l.name === locationName && l.floor_plan_id === plan1.id);
    expect(livingRoom?.floor_plan_id).toBe(plan1.id);

    await openFamilyTab(page, 'floor-plan');
    const plan2Card = page.locator('.card').filter({ hasText: '2F' }).first();
    await expect(plan2Card).toBeVisible({ timeout: 10000 });
    await plan2Card.locator('button[title="设为封面"]').click({ force: true });
    await expectEventually(
      () => api.listFloorPlans(owner.token, family.id),
      (res) => res.status === 200 &&
        res.data.data.some((p: any) => p.id === plan2.id && p.is_cover === true) &&
        res.data.data.some((p: any) => p.id === plan1.id && p.is_cover === false),
    );

    const plan1Card = page.locator('.card').filter({ hasText: '1F' }).first();
    await plan1Card.click();
    const editModal = page.locator('.modal-overlay .modal-panel').filter({ hasText: '关联地点' });
    await expect(editModal).toBeVisible();
    await expect(editModal.getByText(locationName)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(editModal).toBeHidden();

    await openFamilyTab(page, 'locations');
    await expect(linkedLocationCard).toBeVisible();
    await linkedLocationCard.locator('button[title="取消标记"]').click();
    await confirmDialog(page);
    await expectEventually(
      () => api.listLocations(owner.token, family.id),
      (res) => res.status === 200 && !res.data.data.find((l: any) => l.id === livingRoom.id)?.floor_plan_id,
    );
    const deletableLocationCard = page.locator('.card').filter({ hasText: locationName }).first();
    await expect(deletableLocationCard).toBeVisible();
    await deletableLocationCard.locator('button[title="删除"]').click();
    await confirmDialog(page);
    await expect(deletableLocationCard).toHaveCount(0, { timeout: 10000 });
    const afterLoc = await api.listLocations(owner.token, family.id);
    expect(afterLoc.data.data.some((l: any) => l.id === livingRoom.id)).toBe(false);

    await openFamilyTab(page, 'floor-plan');
    await expectEventually(
      () => api.listFloorPlans(owner.token, family.id),
      (res) => res.status === 200 && res.data.data.length === 2,
    );
    for (let i = 0; i < 2; i++) {
      const card = page.locator('.card').filter({ has: page.locator('img') }).first();
      await expect(card).toBeVisible();
      await card.locator('button[title="删除"]').click();
      await confirmDialog(page);
      await expectEventually(
        () => api.listFloorPlans(owner.token, family.id),
        (res) => res.status === 200 && res.data.data.length === 1 - i,
      );
    }
    await expect(page.locator('.card.empty-state')).toBeVisible();
  });
});
