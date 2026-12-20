import { test, expect } from '@playwright/test';
import http from 'node:http';
import type { AddressInfo } from 'node:net';
import * as api from '../../utils/api';
import { browserLogin, confirmDialog, enterFamilyViaUi, expectEventually, openFamilyTab } from '../../utils/browser';
import { db } from '../../utils/db';

interface ReceivedHook {
  method: string;
  url: string;
  headers: http.IncomingHttpHeaders;
  body: any;
}

async function startHookServer() {
  const received: ReceivedHook[] = [];
  const server = http.createServer((req, res) => {
    let raw = '';
    req.on('data', (chunk) => { raw += chunk; });
    req.on('end', () => {
      let body: any = raw;
      try { body = JSON.parse(raw); } catch { /* keep raw */ }
      received.push({ method: req.method || '', url: req.url || '', headers: req.headers, body });
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end('{"ok":true}');
    });
  });
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address() as AddressInfo;
  return {
    url: `http://127.0.0.1:${port}`,
    received,
    close: () => new Promise<void>((resolve) => server.close(() => resolve())),
  };
}

test.describe('家庭与任务 Webhook', () => {
  test('家庭/任务级配置生效、黑名单、事件投递与 hook_logs', async () => {
    const hookServer = await startHookServer();
    try {
      const owner = await api.registerAndLogin('hook_owner');
      const familyName = `E2E Webhook 家庭 ${Date.now()}`;
      const family = (await api.createFamilyAs(owner.token, familyName)).family;

      const member = await api.registerAndLogin('hook_member');
      await api.joinFamilyByCode(member.token, family.invite_code);
      await api.reviewJoinRequest(owner.token, family.id, member.user.id, 'active');
      const forbidden = await api.replaceFamilyWebhooks(member.token, family.id, []);
      expect(forbidden.status).toBe(403);

      const taskA = (await api.createTaskAs(owner.token, family.id, {
        name: `E2E Hook A ${Date.now()}`,
        scheduleData: { time: '09:00' },
        timezone: 'UTC',
      })).data.data;
      const taskB = (await api.createTaskAs(owner.token, family.id, {
        name: `E2E Hook B ${Date.now()}`,
        scheduleData: { time: '09:10' },
        timezone: 'UTC',
      })).data.data;

      const badUrl = await api.replaceFamilyWebhooks(owner.token, family.id, [{
        name: 'bad', enabled: true, url: 'ftp://invalid', method: 'POST', timeout_seconds: 10,
      }]);
      expect(badUrl.status).toBe(400);
      const badEvent = await api.replaceFamilyWebhooks(owner.token, family.id, [{
        name: 'bad-event', enabled: true, url: hookServer.url, method: 'POST', timeout_seconds: 10, events: ['no.such.event'],
      }]);
      expect(badEvent.status).toBe(400);
      const badExcludedOnTask = await api.replaceTaskWebhooks(owner.token, family.id, taskA.id, [{
        name: 'bad-task', enabled: true, url: hookServer.url, method: 'POST', timeout_seconds: 10, excluded_task_ids: [taskB.id],
      }]);
      expect(badExcludedOnTask.status).toBe(400);

      const familyHookName = `family-hook-${Date.now()}`;
      const familyHook = {
        name: familyHookName,
        enabled: true,
        url: `${hookServer.url}/family`,
        method: 'POST',
        headers: { 'X-E2E-Token': 'secret', 'X-E2E-Source': 'family' },
        timeout_seconds: 2,
        events: ['task.updated', 'todo.created', 'todo.completed'],
        excluded_task_ids: [taskB.id],
      };
      const savedFamily = await api.replaceFamilyWebhooks(owner.token, family.id, [familyHook]);
      expect(savedFamily.status).toBe(200);
      const persistedFamily = db.getWebhooks(family.id);
      expect(persistedFamily.some((w: any) => w.name === familyHookName && w.task_id === null && w.enabled === 1)).toBe(true);

      const updateTask = (taskId: string, name: string, time = '09:00') => api.rawRequest('PUT', `/tasks/${taskId}`, {
        task: {
          name,
          kind: 'simple',
          schedule_type: 'daily',
          schedule_data: { time },
          timezone: 'UTC',
        },
        extra: null,
      }, { token: owner.token, familyId: family.id });

      expect((await updateTask(taskB.id, `E2E Hook B 更新 ${Date.now()}`, '09:10')).status).toBe(200);
      await new Promise((resolve) => setTimeout(resolve, 400));
      expect(receivedCount(hookServer.received, 'task.updated', taskB.id)).toBe(0);

      expect((await updateTask(taskA.id, `E2E Hook A 一次更新 ${Date.now()}`)).status).toBe(200);
      await expectEventually(
        () => hookServer.received.length,
        (length) => length >= 1,
      );
      const firstUpdate = hookServer.received.find((r) => r.body?.event === 'task.updated' && r.body?.task?.id === taskA.id);
      expect(firstUpdate).toBeTruthy();
      expect(firstUpdate!.headers['x-e2e-token']).toBe('secret');
      expect(firstUpdate!.headers['x-e2e-source']).toBe('family');
      expect(firstUpdate!.url).toBe('/family');
      expect(firstUpdate!.method).toBe('POST');

      const taskHookName = `task-hook-${Date.now()}`;
      const savedTaskHook = await api.replaceTaskWebhooks(owner.token, family.id, taskA.id, [{
        name: taskHookName,
        enabled: true,
        url: `${hookServer.url}/task`,
        method: 'POST',
        headers: { 'X-E2E-Token': 'task-secret', 'X-E2E-Source': 'task' },
        timeout_seconds: 2,
        events: ['task.updated'],
      }]);
      expect(savedTaskHook.status).toBe(200);
      const taskHooks = await api.listTaskWebhooks(owner.token, family.id, taskA.id);
      expect(taskHooks.data.data.some((w: any) => w.name === taskHookName && w.task_id === taskA.id)).toBe(true);

      expect((await updateTask(taskA.id, `E2E Hook A 二次更新 ${Date.now()}`)).status).toBe(200);
      await expectEventually(
        () => hookServer.received.slice(),
        (rows) => rows.filter((r) => r.body?.event === 'task.updated' && r.body?.task?.id === taskA.id).length >= 3,
      );
      const taskUpdateDeliveries = hookServer.received.filter((r) => r.body?.event === 'task.updated' && r.body?.task?.id === taskA.id);
      const forTask = taskUpdateDeliveries.filter((r) => r.url === '/task');
      const forFamily = taskUpdateDeliveries.filter((r) => r.url === '/family');
      expect(forTask.length).toBeGreaterThanOrEqual(1);
      expect(forFamily.length).toBeGreaterThanOrEqual(2);
      expect(forTask[0].headers['x-e2e-token']).toBe('task-secret');
      expect(forFamily.at(-1)!.headers['x-e2e-token']).toBe('secret');

      const hookLogs = await expectEventually(
        () => db.getHookLogs(taskA.id, 'task.updated'),
        (rows) => rows.some((r: any) => r.hook_name === familyHookName) && rows.some((r: any) => r.hook_name === taskHookName),
      );
      expect(hookLogs.every((r: any) => r.family_id === family.id && r.status === 'success' && r.runner === 'async')).toBe(true);

      const triggered = await api.triggerTaskAs(owner.token, family.id, taskA.id);
      expect(triggered.status).toBe(200);
      await expectEventually(
        () => hookServer.received.slice(),
        (rows) => rows.some((r) => r.body?.event === 'todo.created' && r.body?.task?.id === taskA.id),
      );
      const todoCreated = hookServer.received.find((r) => r.body?.event === 'todo.created' && r.body?.task?.id === taskA.id)!;
      const todoId = todoCreated.body.todo.id;
      expect(todoCreated.url).toBe('/family');

      const todos = await api.listTodosAs(owner.token, family.id);
      expect(todos.data.data.some((t: any) => t.id === todoId && t.task_id === taskA.id)).toBe(true);

      const completed = await api.rawRequest('PUT', `/todos/${todoId}`, {
        todo: { status: 'done', remark: 'E2E 完成' },
        extra: null,
      }, { token: owner.token, familyId: family.id });
      expect(completed.status).toBe(200);
      await expectEventually(
        () => hookServer.received.slice(),
        (rows) => rows.some((r) => r.body?.event === 'todo.completed' && r.body?.todo?.id === todoId),
      );

      await expectEventually(
        () => db.getHookLogs(taskA.id),
        (rows) => rows.some((r: any) => r.event === 'todo.created') && rows.some((r: any) => r.event === 'todo.completed'),
      );
      expect(db.getHookLogs(taskB.id).length).toBe(0);

      await api.replaceTaskWebhooks(owner.token, family.id, taskA.id, []);
      await api.replaceFamilyWebhooks(owner.token, family.id, []);
    } finally {
      await hookServer.close();
    }
  });

  test('UI 校验、创建、编辑/禁用并删除家庭 Webhook', async ({ page }) => {
    const owner = await api.registerAndLogin('hook_ui_owner');
    const familyName = `E2E UI Hook 家庭 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;
    const task = (await api.createTaskAs(owner.token, family.id, {
      name: `E2E UI Hook 任务 ${Date.now()}`,
      scheduleData: { time: '12:00' },
      timezone: 'UTC',
    })).data.data;

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await openFamilyTab(page, 'settings');
    await expect(page.getByRole('heading', { name: '家庭设置' })).toBeVisible();

    const manager = page.locator('[data-testid="family-webhook-manager"]');
    await expect(manager).toBeVisible();
    await manager.locator('[data-testid="webhook-add"]').click();
    const modal = page.locator('[data-testid="webhook-modal"]');
    await expect(modal).toBeVisible();
    await modal.locator('[data-testid="webhook-name"]').fill('invalid-hook');
    await modal.locator('[data-testid="webhook-url"]').fill('ftp://invalid.example/hook');
    await modal.locator('[data-testid="webhook-save"]').click();
    await expect(modal.locator('[data-testid="webhook-error"]')).toBeVisible();
    await modal.locator('[data-testid="webhook-cancel"]').click();
    await expect(modal).toBeHidden();

    const hookName = `ui-hook-${Date.now()}`;
    const hookUrl = 'http://127.0.0.1:9/ui-hook';
    await manager.locator('[data-testid="webhook-add"]').click();
    await expect(modal).toBeVisible();
    await modal.locator('[data-testid="webhook-name"]').fill(hookName);
    await modal.locator('[data-testid="webhook-url"]').fill(hookUrl);
    await modal.locator('[data-testid="webhook-method"]').selectOption('PUT');
    await modal.locator('[data-testid="webhook-timeout"]').fill('15');
    await modal.locator('[data-testid="webhook-headers"]').fill('{"X-UI-Test":"yes"}');
    await modal.locator('[data-testid="webhook-event-task.updated"]').check();
    await modal.locator(`[data-testid="webhook-excluded-${task.id}"]`).check();
    await modal.locator('[data-testid="webhook-save"]').click();
    await expect(modal).toBeHidden({ timeout: 10000 });

    const item = manager.locator('[data-testid="webhook-item"]');
    await expect(item).toHaveCount(1);
    await expect(item).toContainText(hookName);
    await expect(item).toContainText(hookUrl);
    const saved = await api.listFamilyWebhooks(owner.token, family.id);
    expect(saved.status).toBe(200);
    expect(saved.data.data).toHaveLength(1);
    expect(saved.data.data[0]).toMatchObject({
      name: hookName,
      enabled: true,
      url: hookUrl,
      method: 'PUT',
      timeout_seconds: 15,
      headers: { 'X-UI-Test': 'yes' },
      events: ['task.updated'],
      excluded_task_ids: [task.id],
    });
    const bodyRow = db.getWebhooks(family.id)[0];
    expect(bodyRow.name).toBe(hookName);
    expect(bodyRow.method).toBe('PUT');
    expect(bodyRow.timeout_seconds).toBe(15);

    await item.locator('[data-testid="webhook-edit"]').click();
    await expect(modal).toBeVisible();
    await expect(modal.locator('[data-testid="webhook-name"]')).toHaveValue(hookName);
    await expect(modal.locator(`[data-testid="webhook-excluded-${task.id}"]`)).toBeChecked();
    const editedName = `${hookName}-已编辑`;
    await modal.locator('[data-testid="webhook-name"]').fill(editedName);
    await modal.locator('[data-testid="webhook-enabled"]').uncheck();
    await modal.locator('[data-testid="webhook-save"]').click();
    await expect(modal).toBeHidden({ timeout: 10000 });
    await expect(item).toContainText(editedName);
    const afterEdit = await api.listFamilyWebhooks(owner.token, family.id);
    expect(afterEdit.data.data[0].name).toBe(editedName);
    expect(afterEdit.data.data[0].enabled).toBe(false);

    await item.locator('[data-testid="webhook-delete"]').click();
    await confirmDialog(page);
    await expect(item).toHaveCount(0, { timeout: 10000 });
    const afterDelete = await api.listFamilyWebhooks(owner.token, family.id);
    expect(afterDelete.data.data).toHaveLength(0);
  });
});

function receivedCount(rows: ReceivedHook[], event: string, taskId: string) {
  return rows.filter((r) => r.body?.event === event && r.body?.task?.id === taskId).length;
}
