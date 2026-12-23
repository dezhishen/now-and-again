import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin } from '../../utils/browser';

test.describe('API Key 与管理面板', () => {
  test('API Key 作用域、查询参数、分组展开、过期与撤销', async () => {
    const owner = await api.registerAndLogin('apikey_api');
    const family = (await api.createFamilyAs(owner.token, `E2E Key 家庭 ${Date.now()}`)).family;
    const taskName = `E2E Key 任务 ${Date.now()}`;
    const createdTask = await api.createTaskAs(owner.token, family.id, {
      name: taskName,
      scheduleType: 'daily',
      scheduleData: { time: '09:00' },
      timezone: 'UTC',
    });
    expect(createdTask.status).toBe(201);

    // task:read key: header and ?key= both authenticate; write routes denied.
    const created = await api.createApiKey(owner.token, {
      name: '任务只读',
      scopes: ['task:read'],
    });
    expect(created.status).toBe(201);
    const key = created.data.data.api_key;
    expect(key.raw_key).toMatch(/^na_/);
    expect(key.key_prefix).toBe(key.raw_key.slice(0, 12));
    expect(key.scopes).toEqual(['task:read']);
    expect(created.data.data.message).toContain('API Key created');

    const listed = await api.listApiKeys(owner.token);
    expect(listed.status).toBe(200);
    const listedKey = listed.data.data.find((k: any) => k.id === key.id);
    expect(listedKey).toBeTruthy();
    expect(listedKey.raw_key).toBeUndefined();
    expect(listedKey.key_prefix).toBe(key.key_prefix);
    expect(listedKey.scopes).toEqual(['task:read']);

    const viaHeader = await api.rawRequest('GET', '/tasks', undefined, {
      apiKey: key.raw_key,
      familyId: family.id,
    });
    expect(viaHeader.status).toBe(200);
    expect(JSON.stringify(viaHeader.data)).toContain(taskName);

    const viaQuery = await api.rawRequest(
      'GET',
      `/tasks?key=${encodeURIComponent(key.raw_key)}`,
      undefined,
      { familyId: family.id },
    );
    expect(viaQuery.status).toBe(200);
    expect(JSON.stringify(viaQuery.data)).toContain(taskName);

    const calendar = await api.rawRequest('GET', '/calendar?year=2026&month=7', undefined, {
      apiKey: key.raw_key,
      familyId: family.id,
    });
    expect(calendar.status).toBe(200);
    expect(calendar.data.data).toHaveLength(42);

    const usedList = await api.listApiKeys(owner.token);
    const usedKey = usedList.data.data.find((k: any) => k.id === key.id);
    expect(usedKey.last_used_at).toBeTruthy();

    const deniedCalls: Array<{ method: string; path: string; body?: any }> = [
      {
        method: 'POST',
        path: '/tasks',
        body: {
          task: {
            name: 'denied',
            kind: 'simple',
            schedule_type: 'daily',
            schedule_data: { time: '09:00' },
            timezone: 'UTC',
          },
        },
      },
      { method: 'GET', path: '/locations' },
      { method: 'GET', path: '/ics-feeds' },
      { method: 'GET', path: '/users/me' },
      { method: 'GET', path: '/admin/users?page=1&page_size=20' },
    ];
    for (const call of deniedCalls) {
      const res = await api.rawRequest(call.method, call.path, call.body, {
        apiKey: key.raw_key,
        familyId: family.id,
      });
      expect(res.status, `${call.method} ${call.path}`).toBe(403);
    }

    const revoked = await api.revokeApiKey(owner.token, key.id);
    expect(revoked.status).toBe(200);
    const afterRevoke = await api.listApiKeys(owner.token);
    expect(afterRevoke.data.data.some((k: any) => k.id === key.id)).toBe(false);
    expect((await api.rawRequest('GET', '/tasks', undefined, {
      apiKey: key.raw_key,
      familyId: family.id,
    })).status).toBe(401);
    expect((await api.rawRequest(
      'GET',
      `/tasks?key=${encodeURIComponent(key.raw_key)}`,
      undefined,
      { familyId: family.id },
    )).status).toBe(401);

    // Group expansion: read grants all read scopes but no write scopes.
    const readGroup = await api.createApiKey(owner.token, { name: '只读分组', scopes: ['read'] });
    expect(readGroup.status).toBe(201);
    const readKey = readGroup.data.data.api_key;
    expect(new Set(readKey.scopes)).toEqual(new Set([
      'family:read', 'floorplan:read', 'task:read', 'ics:read', 'user:read',
    ]));
    for (const path of ['/tasks', '/locations', '/ics-feeds', '/users/me']) {
      const res = await api.rawRequest('GET', path, undefined, {
        apiKey: readKey.raw_key,
        familyId: family.id,
      });
      expect(res.status, `read group GET ${path}`).toBe(200);
    }
    expect((await api.rawRequest('POST', '/tasks', {
      task: {
        name: 'read-denied',
        kind: 'simple',
        schedule_type: 'daily',
        schedule_data: { time: '09:00' },
        timezone: 'UTC',
      },
    }, { apiKey: readKey.raw_key, familyId: family.id })).status).toBe(403);

    // Write group includes read + write scopes but not admin.
    const writeGroup = await api.createApiKey(owner.token, { name: '读写分组', scopes: ['write'] });
    expect(writeGroup.status).toBe(201);
    const writeKey = writeGroup.data.data.api_key;
    expect(writeKey.scopes).toEqual(expect.arrayContaining([
      'family:write', 'floorplan:write', 'task:read', 'task:write', 'user:read',
    ]));
    expect(writeKey.scopes).not.toContain('admin:read');
    const writeTaskName = `E2E 写入任务 ${Date.now()}`;
    const writeCreate = await api.rawRequest('POST', '/tasks', {
      task: {
        name: writeTaskName,
        kind: 'simple',
        schedule_type: 'daily',
        schedule_data: { time: '10:00' },
        timezone: 'UTC',
      },
    }, { apiKey: writeKey.raw_key, familyId: family.id });
    expect(writeCreate.status).toBe(201);
    const writeTask = writeCreate.data.data;
    const writeDelete = await api.rawRequest('DELETE', `/tasks/${writeTask.id}`, undefined, {
      apiKey: writeKey.raw_key,
      familyId: family.id,
    });
    expect(writeDelete.status).toBe(200);
    const writeAdmin = await api.rawRequest('GET', '/admin/users?page=1&page_size=20', undefined, {
      apiKey: writeKey.raw_key,
    });
    expect(writeAdmin.status).toBe(403);

    // Admin group can read admin APIs but write requires admin:write.
    const adminGroup = await api.createApiKey(owner.token, { name: '管理分组', scopes: ['admin'] });
    expect(adminGroup.status).toBe(201);
    const adminKey = adminGroup.data.data.api_key;
    expect(adminKey.scopes).toEqual(expect.arrayContaining(['admin:read', 'admin:write', 'task:write']));
    const adminUsers = await api.rawRequest('GET', '/admin/users?page=1&page_size=20', undefined, {
      apiKey: adminKey.raw_key,
    });
    expect(adminUsers.status).toBe(200);
    const adminSettings = await api.rawRequest('GET', '/admin/settings', undefined, {
      apiKey: adminKey.raw_key,
    });
    expect(adminSettings.status).toBe(200);
    const adminWrite = await api.rawRequest('PUT', '/admin/settings', {}, {
      apiKey: adminKey.raw_key,
    });
    expect(adminWrite.status).toBe(200);

    // Expired keys authenticate as 401.
    const expired = await api.createApiKey(owner.token, {
      name: '过期 Key',
      scopes: ['task:read'],
      expires_at: new Date(Date.now() - 60_000).toISOString(),
    });
    expect(expired.status).toBe(201);
    expect(expired.data.data.api_key.expires_at).toBeTruthy();
    const expiredUse = await api.rawRequest('GET', '/tasks', undefined, {
      apiKey: expired.data.data.api_key.raw_key,
      familyId: family.id,
    });
    expect(expiredUse.status).toBe(401);
  });

  test('API Key 页面创建只读 Key、展示一次并撤销', async ({ page }) => {
    const owner = await api.registerAndLogin('apikey_ui');
    const family = (await api.createFamilyAs(owner.token, `E2E Key UI 家庭 ${Date.now()}`)).family;

    await browserLogin(page, owner.username, owner.password);
    await page.locator('header button').filter({ hasText: owner.displayName }).click();
    await page.getByRole('button', { name: /API Keys/ }).click();
    await page.waitForURL(/\/api-keys/, { timeout: 10000 });
    await expect(page.getByRole('heading', { name: 'API Keys' })).toBeVisible();
    await page.reload();
    await expect(page.getByRole('heading', { name: 'API Keys' })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText('暂无 API Key')).toBeVisible();

    await page.getByRole('button', { name: /创建 API Key/ }).click();
    const keyName = `UI Key ${Date.now()}`;
    await page.getByPlaceholder('Key 名称，如：家庭自动化脚本').fill(keyName);
    await page.getByRole('button', { name: '读取任务', exact: true }).click();
    await page.getByRole('button', { name: '创建', exact: true }).click();

    const rawCode = page.locator('code.break-all');
    await expect(rawCode).toBeVisible({ timeout: 10000 });
    const rawKey = (await rawCode.innerText()).trim();
    expect(rawKey).toMatch(/^na_/);

    const keyCard = page.locator('.card').filter({ hasText: keyName }).first();
    await expect(keyCard).toBeVisible();
    await expect(keyCard).toContainText('读取任务');
    await expect(keyCard).toContainText(rawKey.slice(0, 12));

    const listed = await api.listApiKeys(owner.token);
    const createdKey = listed.data.data.find((k: any) => k.name === keyName);
    expect(createdKey).toBeTruthy();
    expect(createdKey.scopes).toEqual(['task:read']);
    const useKey = await api.rawRequest('GET', '/tasks', undefined, {
      apiKey: rawKey,
      familyId: family.id,
    });
    expect(useKey.status).toBe(200);

    await keyCard.getByRole('button', { name: '撤销', exact: true }).click();
    await expect(keyCard).toHaveCount(0, { timeout: 10000 });
    await page.getByRole('button', { name: '取消', exact: true }).click();
    await expect(page.getByText('暂无 API Key')).toBeVisible();
    const afterRevoke = await api.listApiKeys(owner.token);
    expect(afterRevoke.data.data.some((k: any) => k.id === createdKey.id)).toBe(false);
    expect((await api.rawRequest('GET', '/tasks', undefined, {
      apiKey: rawKey,
      familyId: family.id,
    })).status).toBe(401);
  });

  test('API Key 列表支持分页与搜索', async ({ page }) => {
    const owner = await api.registerAndLogin('apikey_paging');
    for (let i = 1; i <= 12; i++) {
      const res = await api.createApiKey(owner.token, {
        name: `分页 Key ${String(i).padStart(2, '0')}`,
        scopes: ['task:read'],
      });
      expect(res.status).toBe(201);
    }
    const targetName = `特殊搜索目标 ${Date.now()}`;
    const targetRes = await api.createApiKey(owner.token, {
      name: targetName,
      scopes: ['task:read'],
    });
    expect(targetRes.status).toBe(201);

    await browserLogin(page, owner.username, owner.password);
    await page.goto('/api-keys');
    await expect(page.getByRole('heading', { name: 'API Keys' })).toBeVisible({ timeout: 15000 });

    const cards = page.getByTestId('apikey-card');
    const search = page.getByTestId('apikey-search');
    await expect(cards).toHaveCount(10);
    await expect(page.getByTestId('apikey-page-next')).toBeEnabled();
    expect(await page.getByTestId('apikey-list').evaluate(el => el.scrollHeight <= el.clientHeight)).toBe(true);
    expect(await page.locator('.page-scroll').evaluate(el => el.scrollHeight <= el.clientHeight)).toBe(true);

    await page.getByTestId('apikey-page-next').click();
    await expect(cards).toHaveCount(3);
    await expect(page.getByTestId('apikey-page-next')).toBeDisabled();

    await search.fill(targetName);
    await expect(cards).toHaveCount(1);
    await expect(cards.first()).toContainText(targetName);
    await expect(page.getByTestId('apikey-page-next')).toHaveCount(0);

    await search.fill('definitely-no-such-api-key');
    await expect(cards).toHaveCount(0);
    await expect(page.getByText('未找到匹配的 API Key')).toBeVisible();

    await search.fill('');
    await expect(cards).toHaveCount(10);
    await expect(page.getByTestId('apikey-page-1')).toHaveClass(/bg-primary/);
  });

  test('管理员搜索独立用户并通过界面重置密码', async ({ page }) => {
    const target = await api.registerAndLogin('reset_target');
    const adminCheck = await api.loginAs('admin', '12345678');
    expect(adminCheck.status).toBe(200);

    await browserLogin(page, 'admin', '12345678');
    await page.goto('/admin');
    await expect(page.getByRole('heading', { name: '管理面板' })).toBeVisible();

    const search = page.getByPlaceholder('搜索用户名、邮箱...');
    await search.fill(target.username);
    const row = page.locator('tbody tr').filter({ hasText: target.displayName });
    await expect(row).toBeVisible({ timeout: 10000 });
    await expect(row).toContainText(target.email);

    await row.getByRole('button', { name: '重置密码', exact: true }).click();
    const modal = page.locator('.modal-overlay .modal-panel');
    await expect(modal).toBeVisible();
    await expect(modal.getByText(target.displayName)).toBeVisible();
    await modal.getByRole('button', { name: '确认重置', exact: true }).click();
    await expect(modal).toBeHidden({ timeout: 10000 });

    const toast = page.locator('div.fixed span.flex-1').filter({ hasText: /新密码[:：]/ }).first();
    await expect(toast).toBeVisible({ timeout: 10000 });
    const message = (await toast.innerText()).trim();
    const match = message.match(/新密码[:：]\s*(\S+)/);
    expect(match, `unexpected toast: ${message}`).toBeTruthy();
    const newPassword = match![1];

    const newLogin = await api.loginAs(target.username, newPassword);
    expect(newLogin.status).toBe(200);
    expect(newLogin.token).toBeTruthy();
    const oldLogin = await api.loginAs(target.username, target.password);
    expect(oldLogin.status).toBe(401);

    await search.fill(`不存在-${Date.now()}`);
    await expect(page.getByText('未找到匹配的用户')).toBeVisible({ timeout: 10000 });
  });
});
