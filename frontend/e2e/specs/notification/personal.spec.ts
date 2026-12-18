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

async function loginAndEnsureFamily(page: Page): Promise<void> {
  await uiLogin(page);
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

  test('个人中心：启用渠道并保存免打扰时段后刷新仍持久化', async ({ page }) => {
    await api.login('admin', '12345678');
    const name = uname('Setting');
    createdChannelNames.add(name);

    const createRes = await api.request('POST', '/users/me/notification-channels', {
      name,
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
    expect(createRes.status).toBe(201);
    const channel = unwrap(createRes.data);
    expect(channel?.id).toBeTruthy();

    await uiLogin(page);
    const profile = new ProfilePage(page);
    await profile.goto();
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

    await page.reload();
    await expect(profile.notificationSettingEditor).toBeVisible({ timeout: 15000 });
    await expect(profile.channelSettingLabel(channel.id)).toBeVisible({ timeout: 10000 });
    await expect(profile.settingEnabledCheckbox).toBeChecked();
    await expect(profile.quietEnabledCheckbox).toBeChecked();
    await expect(profile.quietStartInput).toHaveValue('22:30');
    await expect(profile.quietEndInput).toHaveValue('06:30');
    await expect(profile.quietTimezoneInput).toHaveValue('Asia/Shanghai');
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
