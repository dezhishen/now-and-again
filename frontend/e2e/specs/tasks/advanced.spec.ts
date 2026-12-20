import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin, confirmDialog, enterFamilyViaUi, expectEventually, openFamilyTab } from '../../utils/browser';
import { db } from '../../utils/db';

test.describe('任务更新、日志与模板', () => {
  test('UI 编辑任务、启停、触发、查看日志并删除', async ({ page }) => {
    const owner = await api.registerAndLogin('task_ui_owner');
    const familyName = `E2E 任务家庭 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;
    const locationRes = await api.createLocation(owner.token, family.id, { name: `E2E 地点 ${Date.now()}`, kind: 'indoor' });
    expect(locationRes.status).toBe(201);
    const location = locationRes.data.data;

    const taskName = `E2E 任务 ${Date.now()}`;
    const created = await api.createTaskAs(owner.token, family.id, {
      name: taskName,
      kind: 'simple',
      scheduleType: 'daily',
      scheduleData: { time: '08:30' },
      timezone: 'UTC',
    });
    expect(created.status).toBe(201);
    const task = created.data.data;

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await openFamilyTab(page, 'tasks');
    await expect(page.getByRole('heading', { name: '任务', exact: true })).toBeVisible();

    const card = page.locator(`[data-testid="task-card"][data-task-name="${taskName}"]`);
    await expect(card).toBeVisible();
    await card.locator('[data-testid="task-edit-btn"]').click();

    const modal = page.locator('.modal-overlay .modal-panel');
    await expect(modal).toBeVisible();
    const updatedName = `${taskName}-已更新`;
    await modal.locator('[data-testid="task-name"]').fill(updatedName);
    await modal.locator('[data-testid="task-duration"]').fill('45m');
    const assignSection = modal.locator('section').filter({ hasText: '关联地点' }).first();
    await assignSection.locator('select').first().selectOption(location.id);
    await modal.locator('[data-testid="task-submit"]').click();
    await expect(modal).toBeHidden({ timeout: 10000 });

    await expectEventually(
      () => api.getTask(owner.token, family.id, task.id),
      (res) => res.status === 200 && res.data.data.task.name === updatedName,
    );
    const updated = (await api.getTask(owner.token, family.id, task.id)).data.data.task;
    expect(updated.duration).toBe('45m');
    expect(updated.location_id).toBe(location.id);

    const updatedCard = page.locator(`[data-testid="task-card"][data-task-name="${updatedName}"]`);
    await expect(updatedCard).toBeVisible();
    await updatedCard.getByRole('button', { name: '禁用', exact: true }).click();
    await expectEventually(
      () => api.getTask(owner.token, family.id, task.id),
      (res) => res.status === 200 && res.data.data.task.enabled === false,
    );
    await expect(updatedCard.getByRole('button', { name: '启用', exact: true })).toBeVisible();
    await updatedCard.getByRole('button', { name: '启用', exact: true }).click();
    await expectEventually(
      () => api.getTask(owner.token, family.id, task.id),
      (res) => res.status === 200 && res.data.data.task.enabled === true,
    );

    await updatedCard.getByRole('button', { name: '生成', exact: true }).click();
    await expectEventually(
      () => api.listTodosAs(owner.token, family.id),
      (res) => res.status === 200 && res.data.data.some((t: any) => t.task_id === task.id),
    );
    const logsInDb = await expectEventually(
      () => db.getTaskLogs(task.id),
      (rows) => rows.some((row: any) => row.log_type === 'system' && (row.message || '').includes('自动生成待办')),
    );
    expect(logsInDb.length).toBeGreaterThan(0);
    const systemLogs = await api.listTaskLogs(owner.token, family.id, task.id, { type: 'system' });
    expect(systemLogs.status).toBe(200);
    expect(systemLogs.data.data.some((l: any) => l.log_type === 'system')).toBe(true);

    await updatedCard.getByRole('button', { name: '日志', exact: true }).click();
    const logModal = page.locator('.modal-overlay .modal-panel').filter({ hasText: updatedName });
    await expect(logModal).toBeVisible();
    await expect(logModal.getByText(/手动生成待办/).first()).toBeVisible();
    const userLogs = await api.listTaskLogs(owner.token, family.id, task.id, { type: 'user' });
    expect(userLogs.status).toBe(200);
    expect(userLogs.data.data.some((l: any) => l.status === 'manual' && l.log_type === 'user')).toBe(true);
    await logModal.getByRole('checkbox').check();
    await expect(logModal.getByText(/自动生成待办/).first()).toBeVisible({ timeout: 10000 });
    await logModal.locator('button', { hasText: '✕' }).first().click();
    await expect(logModal).toBeHidden();

    await updatedCard.locator('[data-testid="task-delete-btn"]').click();
    await confirmDialog(page);
    await expect(updatedCard).toHaveCount(0, { timeout: 10000 });
    const remaining = await api.listTasksAs(owner.token, family.id);
    expect(remaining.data.data.some((t: any) => t.id === task.id)).toBe(false);
  });

  test('从家庭模板预览并创建任务', async ({ page }) => {
    const owner = await api.registerAndLogin('tmpl_owner');
    const familyName = `E2E 模板家庭 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;
    const code = `e2e_${Date.now()}`;
    const templateName = `E2E 模板 ${Date.now()}`;
    const paramPlaceholder = '输入房间名称';
    const templateRes = await api.createFamilyTemplateAs(owner.token, family.id, {
      template_code: code,
      name: templateName,
      description: 'E2E 模板描述',
      kind: 'simple',
      enabled: true,
      parameters: [{
        key: 'room',
        label: '房间',
        type: 'string',
        required: true,
        default: '厨房',
        placeholder: paramPlaceholder,
      }],
      task_defaults: {
        name: '巡检 {{.room}}',
        schedule_type: 'daily',
        schedule_data: { time: '09:30' },
        duration: '30m',
      },
    });
    expect(templateRes.status).toBe(201);

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await openFamilyTab(page, 'tasks');
    await page.locator('[data-testid="task-template-btn"]').click();

    const picker = page.locator('.modal-overlay .modal-panel');
    await expect(picker.getByRole('heading', { name: '选择模板' })).toBeVisible();
    await picker.getByText(templateName, { exact: true }).click();
    await expect(picker.getByRole('heading', { name: '填写参数' })).toBeVisible();
    const roomInput = picker.getByPlaceholder(paramPlaceholder);
    await expect(roomInput).toBeVisible();
    await roomInput.fill('阳台');
    await picker.getByRole('button', { name: '预览', exact: true }).click();
    await expect(picker.getByRole('button', { name: '填充到任务表单', exact: true })).toBeVisible({ timeout: 10000 });
    await picker.getByRole('button', { name: '填充到任务表单', exact: true }).click();

    const form = page.locator('.modal-overlay .modal-panel').filter({ has: page.locator('[data-testid="task-name"]') });
    await expect(form).toBeVisible();
    await expect(form.locator('[data-testid="task-name"]')).toHaveValue('巡检 阳台');
    await form.locator('[data-testid="task-submit"]').click();
    await expect(form).toBeHidden({ timeout: 10000 });

    const tasks = await api.listTasksAs(owner.token, family.id);
    const created = tasks.data.data.find((t: any) => t.name === '巡检 阳台');
    expect(created).toBeTruthy();
    expect(created.duration).toBe('30m');
    expect(created.schedule_data?.time).toBe('09:30');

    await api.rawRequest('DELETE', `/task-templates/${encodeURIComponent(code)}`, undefined, {
      token: owner.token,
      familyId: family.id,
    });
  });

  test('任务更新、启停、日志与模板渲染接口', async () => {
    const owner = await api.registerAndLogin('task_api_owner');
    const familyName = `E2E 任务接口 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;
    const location = (await api.createLocation(owner.token, family.id, { name: `E2E 接口地点 ${Date.now()}` })).data.data;
    const group = (await api.createGroup(owner.token, family.id, `E2E 接口小组 ${Date.now()}`)).data.data;

    const taskName = `E2E 接口任务 ${Date.now()}`;
    const created = await api.createTaskAs(owner.token, family.id, {
      name: taskName,
      kind: 'simple',
      scheduleType: 'daily',
      scheduleData: { time: '07:15' },
      timezone: 'UTC',
    });
    expect(created.status).toBe(201);
    const task = created.data.data;

    const fetched = await api.getTask(owner.token, family.id, task.id, true);
    expect(fetched.status).toBe(200);
    expect(fetched.data.data.task.name).toBe(taskName);

    const disabled = await api.setTaskEnabled(owner.token, family.id, task.id, false);
    expect(disabled.status).toBe(200);
    expect(disabled.data.data.enabled).toBe(false);
    const enabled = await api.setTaskEnabled(owner.token, family.id, task.id, true);
    expect(enabled.status).toBe(200);
    expect(enabled.data.data.enabled).toBe(true);

    const updatedName = `${taskName}-更新`;
    const updated = await api.rawRequest('PUT', `/tasks/${task.id}`, {
      task: {
        name: updatedName,
        schedule_type: 'weekly',
        schedule_data: { time: '10:00', days: [1, 3] },
        timezone: 'Asia/Shanghai',
        duration: '2h',
        location_id: location.id,
        group_id: group.id,
        display_summary: '接口更新摘要',
      },
      extra: null,
    }, { token: owner.token, familyId: family.id });
    expect(updated.status).toBe(200);
    const afterUpdate = (await api.getTask(owner.token, family.id, task.id)).data.data.task;
    expect(afterUpdate.name).toBe(updatedName);
    expect(afterUpdate.schedule_type).toBe('weekly');
    expect(afterUpdate.schedule_data.days).toEqual([1, 3]);
    expect(afterUpdate.timezone).toBe('Asia/Shanghai');
    expect(afterUpdate.duration).toBe('2h');
    expect(afterUpdate.location_id).toBe(location.id);
    expect(afterUpdate.group_id).toBe(group.id);
    expect(afterUpdate.display_summary).toBe('接口更新摘要');

    const triggered = await api.triggerTaskAs(owner.token, family.id, task.id);
    expect(triggered.status).toBe(200);
    await expectEventually(
      () => db.getTaskLogs(task.id),
      (rows) => rows.some((r: any) => r.log_type === 'system' && (r.message || '').includes('自动生成待办')),
    );
    const systemLogs = await api.listTaskLogs(owner.token, family.id, task.id, { type: 'system', limit: 10, offset: 0 });
    expect(systemLogs.status).toBe(200);
    expect(systemLogs.data.data.length).toBeGreaterThan(0);

    const code = `api_${Date.now()}`;
    const tpl = await api.createFamilyTemplateAs(owner.token, family.id, {
      template_code: code,
      name: `E2E 接口模板 ${Date.now()}`,
      kind: 'simple',
      enabled: true,
      parameters: [{ key: 'room', label: '房间', type: 'string', required: true }],
      task_defaults: { name: '检查 {{.room}}', schedule_type: 'daily', schedule_data: { time: '11:00' } },
    });
    expect(tpl.status).toBe(201);
    const rendered = await api.renderTaskTemplateAs(owner.token, family.id, code, { room: '书房' });
    expect(rendered.status).toBe(200);
    expect(rendered.data.data.task_defaults.name).toBe('检查 书房');

    const deleted = await api.deleteTaskAs(owner.token, family.id, task.id);
    expect(deleted.status).toBe(200);
    const afterDelete = await api.listTasksAs(owner.token, family.id);
    expect(afterDelete.data.data.some((t: any) => t.id === task.id)).toBe(false);
    const deleteAgain = await api.deleteTaskAs(owner.token, family.id, task.id);
    expect(deleteAgain.status).toBe(200);

    await api.rawRequest('DELETE', `/task-templates/${encodeURIComponent(code)}`, undefined, {
      token: owner.token,
      familyId: family.id,
    });
  });
});
