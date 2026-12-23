/**
 * 个人级通知：个人中心渠道管理、免打扰设置、API 契约与入口移除。
 */
import { test, expect, type Page } from '@playwright/test';
import { LoginPage } from '../../pages/login';
import { ProfilePage } from '../../pages/profile';
import * as api from '../../utils/api';
import { db } from '../../utils/db';

const PREFIX = 'E2E-Notify-';
const createdChannelNames = new Set<string>();
let settingTouched = false;

function uname(part: string): string {
  return `${PREFIX}${part}-${Date.now()}-${Math.floor(Math.random() * 1000)}`;
}

function unwrap(body: any): any {
  return body?.data ?? body;
}

async function uiLogin(page: Page): Promise<void> {
  await page.goto('/login');
  const lp = new LoginPage(page);
  await lp.login('admin', '12345678');
  await page.waitForTimeout(500);
}

async function ensureFamily(page: Page): Promise<void> {
  await page.goto('/');
  await page.waitForTimeout(1500);
  if (page.url().includes('/families')) {
    const enter = page.locator('[data-testid="family-enter-btn"]').first();
    if (await enter.count() > 0) {
      await enter.click();
      await page.waitForTimeout(1000);
      return;
    }
    await page.locator('[data-testid="family-create-toggle"]').click();
    await page.locator('[data-testid="family-name-input"]').fill('E2E-Family-' + Date.now());
    await page.locator('[data-testid="family-create-submit"]').click();
    await page.waitForTimeout(1500);
    if (await enter.count() > 0) {
      await enter.click();
      await page.waitForTimeout(1000);
    }
  }
}

async function loginAndEnsureFamily(page: Page): Promise<void> {
  await uiLogin(page);
  await ensureFamily(page);
}

test.afterEach(async () => {
  if (createdChannelNames.size === 0 && !settingTouched) return;
  await api.login('admin', '12345678');
  if (createdChannelNames.size > 0) {
    const res = await api.request('GET', '/users/me/notification-channels');
    const channels = unwrap(res.data);
    if (Array.isArray(channels)) {
      for (const channel of channels) {
        if (createdChannelNames.has(channel.name)) {
          await api.request('DELETE', `/users/me/notification-channels/${channel.id}`);
        }
      }
    }
    createdChannelNames.clear();
  }
  if (settingTouched) {
    await api.request('PUT', '/users/me/notification-settings', {
      enabled: false,
      channel_ids: [],
      quiet_hours: { enabled: false, start: '22:00', end: '08:00', timezone: 'UTC' },
    });
    settingTouched = false;
  }
});

test.describe('个人通知', () => {
  test('个人中心：创建、编辑、删除个人通知渠道并持久化', async ({ page }) => {
    await uiLogin(page);
    const profile = new ProfilePage(page);
    await profile.goto();
    await expect(profile.notificationManager).toBeVisible();
    await expect(profile.notificationSettingEditor).toBeVisible();

    const name = uname('Channel');
    const editedName = `${name}-Edited`;
    createdChannelNames.add(name);
    createdChannelNames.add(editedName);

    await profile.createEmailChannel(name);
    await expect(profile.channelItem(name)).toBeVisible({ timeout: 10000 });

    const row = db.findNotificationChannel(name);
    if (!row) throw new Error(`notification channel ${name} not found in DB`);
    expect(row.user_id).toBeTruthy();
    expect(row.family_id).toBeUndefined();
    expect(row.channel).toBe('email');
    expect(JSON.parse(row.config).smtp_host).toBe('smtp.example.com');
    expect(JSON.parse(row.config).smtp_port).toBe(2525);

    await profile.renameChannel(name, editedName);
    await expect(profile.channelItem(editedName)).toBeVisible({ timeout: 10000 });
    expect(db.findNotificationChannel(name)).toBeNull();
    expect(db.findNotificationChannel(editedName)?.user_id).toBe(row.user_id);

    await profile.deleteChannel(editedName);
    expect(db.findNotificationChannel(editedName)).toBeNull();
  });

  test('待办/任务/家庭/小组的通知配置按钮打开弹窗并可关闭或按 Esc 收起', async ({ page }) => {
    await uiLogin(page);
    await ensureFamily(page);
    const profile = new ProfilePage(page);

    const modules: Array<{ route: string; moduleId: string; title: string }> = [
      { route: '/family', moduleId: 'todo', title: '待办通知设置' },
      { route: '/family/tasks', moduleId: 'chain', title: '任务链下一步通知' },
      { route: '/family/groups', moduleId: 'group', title: '小组加入通知' },
      { route: '/families', moduleId: 'family', title: '家庭加入通知' },
    ];

    for (const item of modules) {
      await page.goto(item.route);
      await expect(profile.eventSettingsSection(item.moduleId)).toHaveCount(0);
      await profile.openEventSettings(item.moduleId);
      await expect(profile.eventSettingsModal(item.moduleId)).toContainText(item.title);
      await expect(profile.eventSettingsSection(item.moduleId)).toBeVisible({ timeout: 15000 });
      await profile.closeEventSettings(item.moduleId);
      await expect(profile.eventSettingsSection(item.moduleId)).toHaveCount(0);
    }

    await page.goto('/family');
    await profile.openEventSettings('todo');
    await page.keyboard.press('Escape');
    await expect(profile.eventSettingsModal('todo')).toBeHidden();
    await expect(profile.eventSettingsSection('todo')).toHaveCount(0);
  });

  test('全局默认留在个人中心，事件通知配置通过待办/任务/家庭/小组模块按钮弹窗独立持久化', async ({ page }) => {
    await api.login('admin', '12345678');
    const name = uname('Setting');
    const dueSoonName = uname('DueSoonChannel');
    createdChannelNames.add(name);
    createdChannelNames.add(dueSoonName);

    const channelPayload = (channelName: string) => ({
      name: channelName,
      channel: 'email',
      enabled: true,
      config: {
        smtp_host: 'smtp.example.com',
        smtp_port: 587,
        from: 'e2e@example.com',
        to: 'notify@example.com',
      },
      sort_order: 0,
    });
    const createRes = await api.request('POST', '/users/me/notification-channels', channelPayload(name));
    expect(createRes.status).toBe(201);
    const channel = unwrap(createRes.data);
    expect(channel?.id).toBeTruthy();
    const dueSoonRes = await api.request('POST', '/users/me/notification-channels', channelPayload(dueSoonName));
    expect(dueSoonRes.status).toBe(201);
    const dueSoonChannel = unwrap(dueSoonRes.data);
    expect(dueSoonChannel?.id).toBeTruthy();

    await uiLogin(page);
    const profile = new ProfilePage(page);
    await profile.goto();

    // Event settings no longer live in the personal center.
    await expect(page.locator('[data-testid^="notification-event-settings-"]')).toHaveCount(0);
    await expect(page.locator('[data-testid="notification-setting-event-daily_digest"]')).toHaveCount(0);
    await expect(page.locator('[data-testid="notification-event-daily_digest"]')).toHaveCount(0);

    await profile.savePersonalSetting({
      channelId: channel.id,
      start: '22:30',
      end: '06:30',
      timezone: 'Asia/Shanghai',
    });
    settingTouched = true;

    await expect.poll(async () => {
      const res = await api.request('GET', '/users/me/notification-settings');
      const setting = unwrap(res.data);
      return {
        enabled: setting?.enabled,
        channel_ids: setting?.channel_ids,
        quiet_hours: setting?.quiet_hours,
      };
    }, { timeout: 10000 }).toMatchObject({
      enabled: true,
      channel_ids: [channel.id],
      quiet_hours: {
        enabled: true,
        start: '22:30',
        end: '06:30',
        timezone: 'Asia/Shanghai',
      },
    });

    const globalSetting = unwrap((await api.request('GET', '/users/me/notification-settings')).data);
    expect(globalSetting).not.toHaveProperty('events');
    expect(globalSetting).not.toHaveProperty('reminder_lead_minutes');
    expect(globalSetting).not.toHaveProperty('digest_time');

    // ── Todo module: event notification settings open from the header button ──
    await ensureFamily(page);
    await expect(page.locator('[data-testid="dashboard-tab-notifications"]')).toHaveCount(0);
    await expect(profile.eventSettingsSection('todo')).toHaveCount(0);
    await profile.openEventSettings('todo');
    await expect(profile.eventSettingsSection('todo')).toBeVisible({ timeout: 15000 });
    await expect(profile.eventSettingsSection('chain')).toHaveCount(0);
    await expect(profile.eventSettingsSection('group')).toHaveCount(0);
    await expect(profile.eventSettingsSection('family')).toHaveCount(0);

    await profile.eventCheckbox('todo', 'todo_due_soon').check();
    await profile.eventChannelCheckbox('todo', 'todo_due_soon', dueSoonChannel.id).check();
    await profile.eventOption('todo', 'todo_due_soon', 'lead_minutes').fill('30');
    await profile.eventQuietOverrideCheckbox('todo', 'todo_due_soon').check();
    await profile.eventQuietEnabledCheckbox('todo', 'todo_due_soon').check();
    await profile.eventQuietStartInput('todo', 'todo_due_soon').fill('23:15');
    await profile.eventQuietEndInput('todo', 'todo_due_soon').fill('05:45');
    await profile.eventQuietTimezoneInput('todo', 'todo_due_soon').fill('UTC');

    await profile.eventOption('todo', 'todo_overdue', 'repeat_interval_minutes').fill('45');
    await profile.eventOption('todo', 'todo_overdue', 'max_repeats').fill('6');
    await profile.eventCheckbox('todo', 'daily_digest').uncheck();
    await profile.eventOption('todo', 'daily_digest', 'send_times').fill('18:00, 07:30');
    await profile.eventOption('todo', 'daily_digest', 'include_overdue').uncheck();
    await profile.eventOption('todo', 'daily_digest', 'include_undated').check();
    await profile.eventOption('todo', 'daily_digest', 'max_items').fill('5');
    await profile.eventSaveButton('todo').click();
    await profile.closeEventSettings('todo');

    await expect.poll(async () => {
      const catalog = unwrap((await api.request('GET', '/users/me/notification-event-settings')).data);
      const byEvent = new Map<string, any>((catalog.settings || []).map((item: any) => [item.event, item]));
      return byEvent.get('daily_digest')?.options?.send_times;
    }, { timeout: 10000 }).toBe('07:30, 18:00');

    let catalog = unwrap((await api.request('GET', '/users/me/notification-event-settings')).data);
    expect(catalog.definitions).toHaveLength(8);
    expect(catalog.definitions.map((item: any) => item.event)).toEqual([
      'family_join_request',
      'family_join_result',
      'group_join_request',
      'group_join_result',
      'chain_next_todo',
      'todo_due_soon',
      'todo_overdue',
      'daily_digest',
    ]);
    const digestDefinition = catalog.definitions.find((item: any) => item.event === 'daily_digest');
    expect(digestDefinition.options.map((field: any) => field.key)).toEqual(
      expect.arrayContaining(['send_times', 'include_overdue', 'include_undated', 'max_items']),
    );
    let byEvent = new Map<string, any>(catalog.settings.map((item: any) => [item.event, item]));
    expect(byEvent.get('todo_due_soon')).toMatchObject({
      enabled: true,
      channel_ids: [dueSoonChannel.id],
      quiet_hours: { enabled: true, start: '23:15', end: '05:45', timezone: 'UTC' },
      options: { lead_minutes: 30 },
    });
    expect(byEvent.get('todo_overdue')).toMatchObject({
      enabled: true,
      channel_ids: [],
      options: { repeat_interval_minutes: 45, max_repeats: 6 },
    });
    expect(byEvent.get('daily_digest')).toMatchObject({
      enabled: false,
      options: {
        send_times: '07:30, 18:00',
        include_overdue: false,
        include_undated: true,
        max_items: 5,
      },
    });

    await page.reload();
    await expect(page.locator('[data-testid="dashboard-tab-notifications"]')).toHaveCount(0);
    await expect(profile.eventSettingsSection('todo')).toHaveCount(0);
    await profile.openEventSettings('todo');
    await expect(profile.eventSettingsSection('todo')).toBeVisible({ timeout: 15000 });
    await expect(profile.eventChannelCheckbox('todo', 'todo_due_soon', dueSoonChannel.id)).toBeChecked();
    await expect(profile.eventOption('todo', 'todo_due_soon', 'lead_minutes')).toHaveValue('30');
    await expect(profile.eventQuietStartInput('todo', 'todo_due_soon')).toHaveValue('23:15');
    await expect(profile.eventOption('todo', 'todo_overdue', 'repeat_interval_minutes')).toHaveValue('45');
    await expect(profile.eventOption('todo', 'todo_overdue', 'max_repeats')).toHaveValue('6');
    await expect(profile.eventCheckbox('todo', 'daily_digest')).not.toBeChecked();
    await expect(profile.eventOption('todo', 'daily_digest', 'send_times')).toHaveValue('07:30, 18:00');
    await expect(profile.eventOption('todo', 'daily_digest', 'include_overdue')).not.toBeChecked();
    await expect(profile.eventOption('todo', 'daily_digest', 'include_undated')).toBeChecked();
    await expect(profile.eventOption('todo', 'daily_digest', 'max_items')).toHaveValue('5');

    // ── Task module: chain next-step notification ──
    await page.goto('/family/tasks');
    await expect(profile.eventSettingsSection('chain')).toHaveCount(0);
    await profile.openEventSettings('chain');
    await expect(profile.eventSettingsSection('chain')).toBeVisible({ timeout: 15000 });
    await profile.eventChannelCheckbox('chain', 'chain_next_todo', dueSoonChannel.id).check();
    await profile.eventSaveButton('chain').click();
    await profile.closeEventSettings('chain');
    await expect.poll(async () => {
      const data = unwrap((await api.request('GET', '/users/me/notification-event-settings')).data);
      const item = (data.settings || []).find((s: any) => s.event === 'chain_next_todo');
      return item?.channel_ids;
    }, { timeout: 10000 }).toEqual([dueSoonChannel.id]);

    // ── Group/user-group module: independent group join events ──
    await page.goto('/family/groups');
    await expect(profile.eventSettingsSection('group')).toHaveCount(0);
    await profile.openEventSettings('group');
    await expect(profile.eventSettingsSection('group')).toBeVisible({ timeout: 15000 });
    await profile.eventCheckbox('group', 'group_join_request').uncheck();
    await profile.eventChannelCheckbox('group', 'group_join_result', dueSoonChannel.id).check();
    await profile.eventSaveButton('group').click();
    await profile.closeEventSettings('group');
    await expect.poll(async () => {
      const data = unwrap((await api.request('GET', '/users/me/notification-event-settings')).data);
      const byId = new Map<string, any>((data.settings || []).map((s: any) => [s.event, s]));
      return {
        requestEnabled: byId.get('group_join_request')?.enabled,
        resultChannels: byId.get('group_join_result')?.channel_ids,
      };
    }, { timeout: 10000 }).toEqual({ requestEnabled: false, resultChannels: [dueSoonChannel.id] });

    // ── Family management module: independent family join events ──
    await page.goto('/families');
    await expect(profile.eventSettingsSection('family')).toHaveCount(0);
    await profile.openEventSettings('family');
    await expect(profile.eventSettingsSection('family')).toBeVisible({ timeout: 15000 });
    await profile.eventCheckbox('family', 'family_join_request').uncheck();
    await profile.eventChannelCheckbox('family', 'family_join_result', dueSoonChannel.id).check();
    await profile.eventSaveButton('family').click();
    await profile.closeEventSettings('family');
    await expect.poll(async () => {
      const data = unwrap((await api.request('GET', '/users/me/notification-event-settings')).data);
      const byId = new Map<string, any>((data.settings || []).map((s: any) => [s.event, s]));
      return {
        requestEnabled: byId.get('family_join_request')?.enabled,
        resultChannels: byId.get('family_join_result')?.channel_ids,
      };
    }, { timeout: 10000 }).toEqual({ requestEnabled: false, resultChannels: [dueSoonChannel.id] });

    // Each module saves independently: todo settings remain untouched.
    catalog = unwrap((await api.request('GET', '/users/me/notification-event-settings')).data);
    byEvent = new Map<string, any>(catalog.settings.map((item: any) => [item.event, item]));
    expect(byEvent.get('todo_due_soon')).toMatchObject({
      enabled: true,
      channel_ids: [dueSoonChannel.id],
      options: { lead_minutes: 30 },
    });
    expect(byEvent.get('todo_overdue')).toMatchObject({
      options: { repeat_interval_minutes: 45, max_repeats: 6 },
    });
    expect(byEvent.get('daily_digest')).toMatchObject({
      enabled: false,
      options: { send_times: '07:30, 18:00', max_items: 5 },
    });
    expect(byEvent.get('family_join_request')).toMatchObject({ enabled: false });
    expect(byEvent.get('group_join_request')).toMatchObject({ enabled: false });

    const dbRow = db.getNotificationSettings().find((item) => {
      try {
        return JSON.parse(item.channel_ids || '[]').includes(channel.id);
      } catch {
        return false;
      }
    });
    if (!dbRow) throw new Error('notification setting row not found in DB');
    expect(dbRow.user_id).toBe(channel.user_id);
    expect(JSON.parse(dbRow.quiet_hours)).toMatchObject({
      enabled: true,
      start: '22:30',
      end: '06:30',
      timezone: 'Asia/Shanghai',
    });
    expect(dbRow.events).toBeUndefined();
    expect(dbRow.reminder_lead_minutes).toBeUndefined();
    expect(dbRow.digest_time).toBeUndefined();

    const eventRows = db.getNotificationEventSettings().filter(row => row.user_id === channel.user_id);
    const dueSoonRow = eventRows.find(row => row.event === 'todo_due_soon');
    if (!dueSoonRow) throw new Error('todo_due_soon event setting row not found in DB');
    expect(dueSoonRow.enabled).toBe(1);
    expect(JSON.parse(dueSoonRow.channel_ids)).toEqual([dueSoonChannel.id]);
    expect(JSON.parse(dueSoonRow.quiet_hours)).toMatchObject({
      enabled: true,
      start: '23:15',
      end: '05:45',
      timezone: 'UTC',
    });
    expect(JSON.parse(dueSoonRow.options)).toMatchObject({ lead_minutes: 30 });
    const digestRow = eventRows.find(row => row.event === 'daily_digest');
    if (!digestRow) throw new Error('daily_digest event setting row not found in DB');
    expect(digestRow.enabled).toBe(0);
    expect(JSON.parse(digestRow.options)).toMatchObject({
      send_times: '07:30, 18:00',
      include_overdue: false,
      include_undated: true,
      max_items: 5,
    });
    const familyRequestRow = eventRows.find(row => row.event === 'family_join_request');
    expect(familyRequestRow?.enabled).toBe(0);
    if (!familyRequestRow) throw new Error('family_join_request event setting row not found in DB');
    const groupRequestRow = eventRows.find(row => row.event === 'group_join_request');
    expect(groupRequestRow?.enabled).toBe(0);
    if (!groupRequestRow) throw new Error('group_join_request event setting row not found in DB');
  });

  test('个人通知 API：鉴权、插件 Schema 校验与旧路由已移除', async () => {
    const unauth = await fetch('http://localhost:8080/api/users/me/notification-channels');
    expect(unauth.status).toBe(401);

    await api.login('admin', '12345678');
    const token = api.getToken();

    const pluginsRes = await api.request('GET', '/notification-channel-plugins');
    expect(pluginsRes.status).toBe(200);
    const plugins = unwrap(pluginsRes.data);
    const email = plugins.find((plugin: any) => plugin.name === 'email');
    expect(email).toBeTruthy();
    expect(email.config_schema.map((field: any) => field.key)).toEqual(
      expect.arrayContaining(['smtp_host', 'smtp_port', 'from', 'to']),
    );

    const badRes = await api.request('POST', '/users/me/notification-channels', {
      name: uname('BadConfig'),
      channel: 'email',
      enabled: true,
      config: { smtp_host: '', smtp_port: 587, from: 'e2e@example.com', to: 'notify@example.com' },
    });
    expect(badRes.status).toBe(400);

    const personal = await fetch('http://localhost:8080/api/users/me/notification-channels', {
      headers: { Authorization: `Bearer ${token}` },
    });
    expect(personal.status).toBe(200);
    expect(personal.headers.get('content-type') || '').toContain('application/json');

    for (const legacyPath of [
      '/api/notification-channels',
      '/api/notification-settings',
      '/api/tasks/00000000-0000-0000-0000-000000000000/notification-settings',
      '/api/notification-policies',
    ]) {
      const res = await fetch(`http://localhost:8080${legacyPath}`, {
        headers: {
          Authorization: `Bearer ${token}`,
          'X-Family-Id': '00000000-0000-0000-0000-000000000000',
        },
      });
      expect(res.headers.get('content-type') || '').toContain('text/html');
    }
  });

  test('家庭设置与任务表单不再出现通知配置入口', async ({ page }) => {
    await api.login('admin', '12345678');
    await loginAndEnsureFamily(page);

    await page.goto('/family/settings');
    await expect(page.getByRole('heading', { name: '家庭设置' })).toBeVisible({ timeout: 15000 });
    await expect(page.locator('[data-testid="notification-channel-manager"]')).toHaveCount(0);
    await expect(page.locator('[data-testid="notification-setting-editor"]')).toHaveCount(0);
    await expect(page.getByText('个人通知设置')).toHaveCount(0);

    await page.goto('/family/tasks');
    await expect(page.locator('[data-testid="task-create-btn"]')).toBeVisible({ timeout: 15000 });
    await page.locator('[data-testid="task-create-btn"]').click();
    await expect(page.locator('[data-testid="task-modal-title"]')).toBeVisible();
    await page.locator('[data-testid="task-tab-advanced"]').click();
    await expect(page.locator('[data-testid="notification-setting-editor"]')).toHaveCount(0);
    await expect(page.locator('[data-testid="notification-channel-manager"]')).toHaveCount(0);
    await expect(page.getByText('个人通知设置')).toHaveCount(0);
  });
});
