import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin } from '../../utils/browser';

test.describe('注册、个人资料与密码', () => {
  test('UI 注册后可登录、修改资料并修改密码', async ({ page }) => {
    const username = api.makeUsername('ui_reg');
    const email = `${username}@example.com`;
    const oldPassword = 'E2ePass123!';
    const newPassword = 'E2ePass456!';
    const displayName = `UI 用户 ${Date.now()}`;

    await page.goto('/register');
    await expect(page.getByRole('heading', { name: '注册账号' })).toBeVisible();
    await page.getByPlaceholder('如：李四').fill(displayName);
    await page.getByPlaceholder('用于登录').fill(username);
    await page.getByPlaceholder('user@example.com').fill(email);
    await page.getByPlaceholder('至少 8 位').fill(oldPassword);
    await page.getByRole('button', { name: '注册', exact: true }).click();

    await page.waitForURL((url) => url.pathname.includes('/login'), { timeout: 15000 });
    await browserLogin(page, username, oldPassword);

    await page.goto('/profile');
    await expect(page.getByRole('heading', { name: '个人中心' })).toBeVisible({ timeout: 15000 });
    const displayInput = page.getByPlaceholder('你的显示名称');
    const phoneInput = page.getByPlaceholder('可选');
    await expect(displayInput).toHaveValue(displayName);
    await displayInput.fill(`${displayName}-改`);
    await phoneInput.fill('13800138000');
    await page.getByRole('button', { name: '保存修改' }).click();
    await expect(page.getByRole('button', { name: /已保存/ })).toBeVisible({ timeout: 10000 });

    const token = (await api.loginAs(username, oldPassword)).token;
    expect(token).toBeTruthy();
    const me = await api.getMe(token);
    expect(me.status).toBe(200);
    expect(me.data.data.display_name).toBe(`${displayName}-改`);
    expect(me.data.data.phone).toBe('13800138000');

    await page.getByRole('button', { name: '修改密码' }).click();
    const modal = page.locator('.modal-overlay .modal-panel');
    await expect(modal).toBeVisible();
    const pwdInputs = modal.locator('input[type="password"]');
    await pwdInputs.nth(0).fill(oldPassword);
    await pwdInputs.nth(1).fill(newPassword);
    await pwdInputs.nth(2).fill(`${newPassword}-different`);
    await expect(modal.getByText('两次输入的密码不一致')).toBeVisible();
    await expect(modal.getByRole('button', { name: '确认修改' })).toBeDisabled();

    await pwdInputs.nth(2).fill(newPassword);
    await modal.getByRole('button', { name: '确认修改' }).click();
    await expect(modal).toBeHidden({ timeout: 10000 });
    await expect(page.getByText('密码修改成功')).toBeVisible({ timeout: 10000 });

    await expect.poll(async () => (await api.loginAs(username, oldPassword)).status).toBe(401);
    await expect.poll(async () => (await api.loginAs(username, newPassword)).status).toBe(200);
  });

  test('注册/登录校验、资料更新与密码接口状态', async () => {
    const username = api.makeUsername('api_reg');
    const email = `${username}@example.com`;
    const password = 'E2ePass123!';
    const newPassword = 'E2ePass456!';

    const invalid = await api.registerUser({
      username: api.makeUsername('bad'),
      email: 'not-an-email',
      password: 'short',
      display_name: 'Bad User',
    });
    expect(invalid.status).toBe(400);

    const created = await api.registerUser({
      username,
      email,
      password,
      display_name: 'API 用户',
    });
    expect(created.status).toBe(201);

    const duplicate = await api.registerUser({
      username,
      email,
      password,
      display_name: '重复用户',
    });
    expect(duplicate.status).toBe(409);

    const wrong = await api.loginAs(username, 'WrongPass123!');
    expect(wrong.status).toBe(401);

    const login = await api.loginAs(username, password);
    expect(login.status).toBe(200);
    expect(login.token).toBeTruthy();

    const updated = await api.updateMe(login.token, {
      display_name: 'API 用户改',
      phone: '13900139000',
    });
    expect(updated.status).toBe(200);
    const me = await api.getMe(login.token);
    expect(me.data.data.display_name).toBe('API 用户改');
    expect(me.data.data.phone).toBe('13900139000');

    const wrongOld = await api.changePassword(login.token, 'WrongOld123!', newPassword);
    expect(wrongOld.status).toBe(400);
    const shortNew = await api.changePassword(login.token, password, 'short');
    expect(shortNew.status).toBe(400);
    const changed = await api.changePassword(login.token, password, newPassword);
    expect(changed.status).toBe(200);

    expect((await api.loginAs(username, password)).status).toBe(401);
    expect((await api.loginAs(username, newPassword)).status).toBe(200);
  });
});
