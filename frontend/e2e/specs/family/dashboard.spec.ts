import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin, enterFamilyViaUi } from '../../utils/browser';

test.use({ timezoneId: 'UTC' });

function todayUtcDate() {
  return new Date().toISOString().slice(0, 10);
}

test.describe('首页概览与待办风格', () => {
  test('概览以当前用户视角聚合家庭、任务、待办和小组统计', async ({ page }) => {
    const owner = await api.registerAndLogin('dashboard_overview');
    const helperA = await api.registerAndLogin('dashboard_join_a');
    const helperB = await api.registerAndLogin('dashboard_join_b');
    const stamp = Date.now();
    const activeFamily = (await api.createFamilyAs(owner.token, `E2E 概览主家庭 ${stamp}`)).family;

    const secondFamily = (await api.createFamilyAs(helperA.token, `E2E 概览第二家庭 ${stamp}`)).family;
    expect((await api.joinFamilyByCode(owner.token, secondFamily.invite_code)).status).toBe(201);
    expect((await api.reviewJoinRequest(helperA.token, secondFamily.id, owner.user.id, 'active')).status).toBe(200);

    const archivedFamily = (await api.createFamilyAs(helperB.token, `E2E 概览归档家庭 ${stamp}`)).family;
    expect((await api.joinFamilyByCode(owner.token, archivedFamily.invite_code)).status).toBe(201);
    expect((await api.reviewJoinRequest(helperB.token, archivedFamily.id, owner.user.id, 'active')).status).toBe(200);
    const archived = await api.rawRequest('DELETE', `/families/${archivedFamily.id}`, undefined, { token: helperB.token });
    expect(archived.status, JSON.stringify(archived.data)).toBe(200);

    const group = await api.rawRequest('POST', '/groups', { name: `概览小组 ${stamp}` }, {
      token: owner.token,
      familyId: activeFamily.id,
    });
    expect(group.status).toBe(201);

    const firstTask = await api.createTaskAs(owner.token, activeFamily.id, {
      name: `概览任务A ${stamp}`,
      scheduleType: 'daily',
      scheduleData: { time: '09:00' },
    });
    expect(firstTask.status).toBe(201);
    const secondTask = await api.createTaskAs(owner.token, activeFamily.id, {
      name: `概览任务B ${stamp}`,
      scheduleType: 'daily',
      scheduleData: { time: '10:00' },
    });
    expect(secondTask.status).toBe(201);
    const disabled = await api.setTaskEnabled(owner.token, activeFamily.id, secondTask.data.data.id, false);
    expect(disabled.status).toBe(200);

    const triggered = await api.triggerTaskAs(owner.token, activeFamily.id, firstTask.data.data.id);
    expect(triggered.status).toBe(200);

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, activeFamily.name);
    await page.getByTestId('dashboard-tab-overview').click();

    await expect(page.getByTestId('overview-families')).toContainText('3', { timeout: 15000 });
    await expect(page.getByTestId('overview-families')).toContainText('活跃 2');
    await expect(page.getByTestId('overview-families')).toContainText('归档 1');
    await expect(page.getByTestId('overview-families')).toContainText('我创建 1');
    await expect(page.getByTestId('overview-tasks')).toContainText('2');
    await expect(page.getByTestId('overview-tasks')).toContainText('启用 1');
    await expect(page.getByTestId('overview-todos')).toContainText('1');
    await expect(page.getByTestId('overview-todos')).toContainText('已逾期 0');
    await expect(page.getByTestId('overview-groups')).toContainText('1');
    await expect(page.getByTestId('overview-groups')).toContainText('已加入 1');
  });

  test('待办可在卡片与日历视角间切换并持久化，日历支持今天/本周/日历和快速操作', async ({ page }) => {
    const owner = await api.registerAndLogin('dashboard_todo_views');
    const stamp = Date.now();
    const familyName = `E2E 待办视角 ${stamp}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;

    const doneName = `风格完成待办 ${stamp}`;
    const skipName = `风格跳过待办 ${stamp}`;
    for (const [name, time] of [[doneName, '12:00'], [skipName, '12:30']] as const) {
      const created = await api.createTaskAs(owner.token, family.id, {
        name,
        scheduleType: 'once',
        scheduleData: { date: todayUtcDate(), time },
        duration: '30m',
      });
      expect(created.status).toBe(201);
      const triggered = await api.triggerTaskAs(owner.token, family.id, created.data.data.id);
      expect(triggered.status).toBe(200);
    }

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);

    await expect(page.getByTestId('todo-style-list')).toHaveClass(/bg-primary/, { timeout: 15000 });
    await expect(page.locator(`[data-testid="todo-card"]`).filter({ hasText: doneName })).toBeVisible();

    await page.getByTestId('todo-style-calendar').click();
    await expect(page.getByTestId('todo-style-calendar')).toHaveClass(/bg-primary/);
    await expect(page.getByTestId('todo-calendar-today')).toHaveClass(/bg-primary/);
    await expect(page.getByTestId('todo-calendar-view')).toContainText(doneName);
    await expect(page.getByTestId('todo-calendar-view')).toContainText(skipName);

    await page.getByTestId('todo-calendar-week').click();
    await expect(page.getByTestId('calendar-week-grid')).toBeVisible();
    await expect(page.getByTestId('calendar-week-grid')).toContainText(doneName);

    await page.getByTestId('todo-calendar-month').click();
    await expect(page.getByTestId('calendar-month-grid')).toBeVisible();
    await expect(page.getByTestId('calendar-selected-day')).toContainText(doneName);

    const me = await api.getMe(owner.token);
    expect(me.data.data.todo_view_style).toBe('calendar');
    expect(me.data.data.todo_calendar_view).toBe('month');

    await page.reload();
    await expect(page.getByTestId('todo-style-calendar')).toHaveClass(/bg-primary/, { timeout: 15000 });
    await expect(page.getByTestId('todo-calendar-month')).toHaveClass(/bg-primary/);
    await expect(page.getByTestId('calendar-month-grid')).toBeVisible();
    await expect(page.getByTestId('calendar-selected-day')).toContainText(doneName);

    const doneItem = page.getByTestId('calendar-todo-item').filter({ hasText: doneName });
    await doneItem.getByRole('button', { name: '完成' }).click();
    await expect(page.getByTestId('calendar-todo-item').filter({ hasText: doneName })).toHaveCount(0, { timeout: 15000 });

    const skipItem = page.getByTestId('calendar-todo-item').filter({ hasText: skipName });
    await skipItem.getByRole('button', { name: '跳过' }).click();
    await expect(page.getByTestId('calendar-todo-item').filter({ hasText: skipName })).toHaveCount(0, { timeout: 15000 });

    await expect.poll(async () => {
      const res = await api.listTodosAs(owner.token, family.id);
      const rows = (res.data?.data || res.data || []) as any[];
      return rows.filter(row => row.status === 'pending' && (row.task_name === doneName || row.task_name === skipName)).length;
    }, { timeout: 15000 }).toBe(0);

    await page.getByTestId('todo-style-list').click();
    await expect(page.getByTestId('todo-style-list')).toHaveClass(/bg-primary/);
    await expect(page.getByTestId('todo-calendar-view')).toHaveCount(0);
  });
});
