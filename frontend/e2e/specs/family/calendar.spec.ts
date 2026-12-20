import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin, enterFamilyViaUi } from '../../utils/browser';

test.use({ timezoneId: 'UTC' });

function currentYearMonth() {
  const now = new Date();
  return { year: now.getUTCFullYear(), month: now.getUTCMonth() + 1 };
}

function monthLabel(year: number, month: number) {
  return `${year}年${month}月`;
}

function shiftMonth(year: number, month: number, delta: number) {
  const d = new Date(Date.UTC(year, month - 1 + delta, 1));
  return { year: d.getUTCFullYear(), month: d.getUTCMonth() + 1 };
}

test.describe('日历视图', () => {
  test('日历接口返回网格、事件并支持小组过滤与参数校验', async () => {
    const owner = await api.registerAndLogin('calendar_api');
    const family = (await api.createFamilyAs(owner.token, `E2E 日历家庭 ${Date.now()}`)).family;

    const g1Res = await api.createGroup(owner.token, family.id, `日历小组A ${Date.now()}`);
    expect(g1Res.status).toBe(201);
    const g1 = g1Res.data.data;
    const g2Res = await api.createGroup(owner.token, family.id, `日历小组B ${Date.now()}`);
    expect(g2Res.status).toBe(201);
    const g2 = g2Res.data.data;

    const t1Name = `日历每早 ${Date.now()}`;
    const t1Res = await api.createTaskAs(owner.token, family.id, {
      name: t1Name,
      kind: 'simple',
      scheduleType: 'daily',
      scheduleData: { time: '09:30' },
      timezone: 'UTC',
      groupId: g1.id,
    });
    expect(t1Res.status).toBe(201);
    const t1 = t1Res.data.data;

    const t2Name = `日历午间 ${Date.now()}`;
    const t2Res = await api.createTaskAs(owner.token, family.id, {
      name: t2Name,
      kind: 'simple',
      scheduleType: 'daily',
      scheduleData: { time: '12:00' },
      timezone: 'UTC',
      groupId: g2.id,
    });
    expect(t2Res.status).toBe(201);
    const t2 = t2Res.data.data;

    const disabledName = `日历禁用 ${Date.now()}`;
    const disabledRes = await api.createTaskAs(owner.token, family.id, {
      name: disabledName,
      kind: 'simple',
      scheduleType: 'daily',
      scheduleData: { time: '14:00' },
      timezone: 'UTC',
    });
    expect(disabledRes.status).toBe(201);
    const disable = await api.setTaskEnabled(owner.token, family.id, disabledRes.data.data.id, false);
    expect(disable.status).toBe(200);

    const cal = await api.getCalendar(owner.token, family.id, 2026, 7, undefined, 'UTC');
    expect(cal.status).toBe(200);
    const days = cal.data.data;
    expect(days).toHaveLength(42);
    expect(days.filter((d: any) => d.isCurrentMonth)).toHaveLength(31);

    const day15 = days.find((d: any) => d.date === '2026-07-15');
    expect(day15).toBeTruthy();
    expect(day15.events.map((e: any) => e.name)).toEqual([t1Name, t2Name]);
    expect(day15.events[0].time).toBe('09:30');
    expect(day15.events[0].task_id).toBe(t1.id);
    expect(day15.events[0].group_name).toBe(g1.name);
    expect(day15.events[1].time).toBe('12:00');

    const allNames = days.flatMap((d: any) => d.events.map((e: any) => e.name));
    expect(allNames).toContain(t1Name);
    expect(allNames).toContain(t2Name);
    expect(allNames).not.toContain(disabledName);

    const filtered = await api.getCalendar(owner.token, family.id, 2026, 7, g1.id, 'UTC');
    expect(filtered.status).toBe(200);
    const filteredEvents = filtered.data.data.flatMap((d: any) => d.events);
    expect(filteredEvents.length).toBeGreaterThan(0);
    expect(filteredEvents.every((e: any) => e.task_id === t1.id && e.name === t1Name)).toBe(true);

    for (const [year, month] of [[0, 7], [2026, 0], [2026, 13]]) {
      const bad = await api.rawRequest(
        'GET',
        `/calendar?year=${year}&month=${month}`,
        undefined,
        { token: owner.token, familyId: family.id },
      );
      expect(bad.status).toBe(400);
    }
  });

  test('日历页面展示事件、按小组过滤并切换月份', async ({ page }) => {
    const owner = await api.registerAndLogin('calendar_ui');
    const familyName = `E2E 日历 UI 家庭 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;

    const g1Res = await api.createGroup(owner.token, family.id, `UI小组A ${Date.now()}`);
    expect(g1Res.status).toBe(201);
    const g1 = g1Res.data.data;
    const g2Res = await api.createGroup(owner.token, family.id, `UI小组B ${Date.now()}`);
    expect(g2Res.status).toBe(201);
    const g2 = g2Res.data.data;

    const t1Name = `UI日历事件A ${Date.now()}`;
    expect((await api.createTaskAs(owner.token, family.id, {
      name: t1Name,
      scheduleType: 'daily',
      scheduleData: { time: '08:30' },
      timezone: 'UTC',
      groupId: g1.id,
    })).status).toBe(201);
    const t2Name = `UI日历事件B ${Date.now()}`;
    expect((await api.createTaskAs(owner.token, family.id, {
      name: t2Name,
      scheduleType: 'daily',
      scheduleData: { time: '10:45' },
      timezone: 'UTC',
      groupId: g2.id,
    })).status).toBe(201);
    const disabledName = `UI日历禁用 ${Date.now()}`;
    const disabledRes = await api.createTaskAs(owner.token, family.id, {
      name: disabledName,
      scheduleType: 'daily',
      scheduleData: { time: '13:00' },
      timezone: 'UTC',
    });
    expect((await api.setTaskEnabled(owner.token, family.id, disabledRes.data.data.id, false)).status).toBe(200);

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await page.goto('/calendar');

    const { year, month } = currentYearMonth();
    await expect(page.getByRole('heading', { name: monthLabel(year, month), exact: true })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText(t1Name, { exact: true }).first()).toBeVisible();
    await expect(page.getByText(t2Name, { exact: true }).first()).toBeVisible();
    await expect(page.getByText(disabledName, { exact: true })).toHaveCount(0);

    const groupSelect = page.locator('select').first();
    await groupSelect.selectOption(g1.id);
    await expect(page.getByText(t2Name, { exact: true })).toHaveCount(0, { timeout: 10000 });
    await expect(page.getByText(t1Name, { exact: true }).first()).toBeVisible();

    await groupSelect.selectOption('');
    await expect(page.getByText(t2Name, { exact: true }).first()).toBeVisible({ timeout: 10000 });

    const next = shiftMonth(year, month, 1);
    await page.getByRole('button', { name: '▶', exact: true }).click();
    await expect(page.getByRole('heading', { name: monthLabel(next.year, next.month), exact: true })).toBeVisible({ timeout: 10000 });
    await page.getByRole('button', { name: '◀', exact: true }).click();
    await expect(page.getByRole('heading', { name: monthLabel(year, month), exact: true })).toBeVisible({ timeout: 10000 });

    await page.getByRole('button', { name: '▶', exact: true }).click();
    await expect(page.getByRole('heading', { name: monthLabel(next.year, next.month), exact: true })).toBeVisible({ timeout: 10000 });
    await page.getByRole('button', { name: '今天', exact: true }).click();
    await expect(page.getByRole('heading', { name: monthLabel(year, month), exact: true })).toBeVisible({ timeout: 10000 });
  });

  test('日历嵌入页使用 API Key 鉴权并展示事件', async ({ page }) => {
    const owner = await api.registerAndLogin('calendar_embed');
    const family = (await api.createFamilyAs(owner.token, `E2E 日历嵌入 ${Date.now()}`)).family;
    const eventName = `嵌入日历事件 ${Date.now()}`;
    const taskRes = await api.createTaskAs(owner.token, family.id, {
      name: eventName,
      scheduleType: 'daily',
      scheduleData: { time: '11:15' },
      timezone: 'UTC',
    });
    expect(taskRes.status).toBe(201);

    const keyRes = await api.createApiKey(owner.token, {
      name: '日历嵌入只读',
      scopes: ['task:read'],
    });
    expect(keyRes.status).toBe(201);
    const rawKey = keyRes.data.data.api_key.raw_key;

    await page.goto(`/calendar/${family.id}?key=${encodeURIComponent(rawKey)}`);
    const { year, month } = currentYearMonth();
    await expect(page.getByRole('heading', { name: monthLabel(year, month), exact: true })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText(eventName, { exact: true }).first()).toBeVisible({ timeout: 10000 });
  });
});
