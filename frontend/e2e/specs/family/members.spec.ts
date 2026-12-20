import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin, confirmDialog, enterFamilyViaUi, expectEventually, openFamilyTab } from '../../utils/browser';

test.describe('家庭成员管理', () => {
  test('owner 审核加入、修改角色并移除成员', async ({ page }) => {
    const owner = await api.registerAndLogin('mem_owner');
    const familyName = `E2E 成员家庭 ${Date.now()}`;
    const familyRes = await api.createFamilyAs(owner.token, familyName);
    expect(familyRes.status).toBe(201);
    const family = familyRes.family;

    const member = await api.registerAndLogin('mem_user');
    const join = await api.joinFamilyByCode(member.token, family.invite_code);
    expect([200, 201]).toContain(join.status);

    const pending = await api.listJoinRequests(owner.token, family.id);
    expect(pending.data.data.some((m: any) => m.user_id === member.user.id && m.status === 'pending')).toBe(true);

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await openFamilyTab(page, 'members');
    await expect(page.getByRole('heading', { name: '成员管理' })).toBeVisible();

    await page.getByRole('button', { name: /待审核/ }).click();
    const requestCard = page.locator('.card').filter({ hasText: member.displayName }).first();
    await expect(requestCard).toBeVisible();
    await requestCard.getByRole('button', { name: '通过', exact: true }).click();

    const memberCard = page.locator('.card').filter({ hasText: member.displayName }).first();
    await expect(memberCard).toBeVisible({ timeout: 10000 });
    await expectEventually(
      () => api.listMembers(owner.token, family.id),
      (res) => res.status === 200 && res.data.data.some((m: any) => m.user_id === member.user.id && m.status === 'active'),
    );

    const roleSelect = memberCard.locator('select');
    await expect(roleSelect).toBeVisible();
    await roleSelect.selectOption('admin');
    await expectEventually(
      () => api.listMembers(owner.token, family.id),
      (res) => res.status === 200 && res.data.data.some((m: any) => m.user_id === member.user.id && m.role === 'admin'),
    );

    await memberCard.getByRole('button', { name: '移除', exact: true }).click();
    await confirmDialog(page);
    await expectEventually(
      () => api.listMembers(owner.token, family.id),
      (res) => res.status === 200 && !res.data.data.some((m: any) => m.user_id === member.user.id),
    );
    await expect(memberCard).toHaveCount(0, { timeout: 10000 });
  });

  test('拒绝了待审核申请，且普通成员不能管理成员', async ({ page }) => {
    const owner = await api.registerAndLogin('mem_owner2');
    const familyName = `E2E 成员拒绝 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;

    const rejected = await api.registerAndLogin('mem_reject');
    await api.joinFamilyByCode(rejected.token, family.invite_code);

    const active = await api.registerAndLogin('mem_active');
    await api.joinFamilyByCode(active.token, family.invite_code);
    const approveActive = await api.reviewJoinRequest(owner.token, family.id, active.user.id, 'active');
    expect(approveActive.status).toBe(200);

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await openFamilyTab(page, 'members');
    await page.getByRole('button', { name: /待审核/ }).click();
    const requestCard = page.locator('.card').filter({ hasText: rejected.displayName }).first();
    await expect(requestCard).toBeVisible();
    await requestCard.getByRole('button', { name: '拒绝', exact: true }).click();
    await expect(requestCard).toHaveCount(0, { timeout: 10000 });

    const requests = await api.listJoinRequests(owner.token, family.id);
    expect(requests.data.data.some((m: any) => m.user_id === rejected.user.id)).toBe(false);
    const members = await api.listMembers(owner.token, family.id);
    expect(members.data.data.some((m: any) => m.user_id === rejected.user.id)).toBe(false);

    expect((await api.listMembers(active.token, family.id)).status).toBe(200);
    const changeByMember = await api.updateMemberRole(active.token, family.id, owner.user.id, 'member');
    expect(changeByMember.status).toBe(403);
    const removeByMember = await api.removeMember(active.token, family.id, owner.user.id);
    expect(removeByMember.status).toBe(403);
    const reviewByMember = await api.reviewJoinRequest(active.token, family.id, rejected.user.id, 'active');
    expect(reviewByMember.status).toBe(403);
  });
});
