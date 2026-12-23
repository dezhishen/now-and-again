/**
 * ICS 订阅测试：进入家庭 → 访问 ICS 页面
 */
import { test, expect } from '@playwright/test';
import * as api from '../../utils/api';
import { browserLogin, enterFamilyViaUi } from '../../utils/browser';

test.describe('ICS 订阅', () => {

  test('ICS 页面可访问', async ({ page }) => {
    await page.goto('/login');
    await page.getByPlaceholder('输入用户名').fill('admin');
    await page.getByPlaceholder('输入密码').fill('12345678');
    await page.locator('[data-testid="login-submit"]').click();
    await page.waitForTimeout(3000);

    const enter = page.locator('[data-testid="family-enter-btn"]').first();
    if (await enter.count() > 0) await enter.click();
    await page.waitForTimeout(2000);

    await page.goto('/family/ics');
    await page.waitForLoadState('networkidle');
    expect(page.url()).toContain('/family/ics');
  });

  test('ICS 订阅列表支持分页与搜索', async ({ page }) => {
    const owner = await api.registerAndLogin('ics_paging');
    const familyName = `E2E ICS 分页 ${Date.now()}`;
    const family = (await api.createFamilyAs(owner.token, familyName)).family;
    for (let i = 1; i <= 12; i++) {
      const res = await api.rawRequest('POST', '/ics-feeds', {
        name: `分页订阅 ${String(i).padStart(2, '0')}`,
        description: 'paged feed',
        filter_days: 7,
        filter_type: 'all',
        auth_type: 'api_key',
      }, { token: owner.token, familyId: family.id });
      expect(res.status).toBe(201);
    }
    const targetName = `特殊订阅搜索目标 ${Date.now()}`;
    const targetRes = await api.rawRequest('POST', '/ics-feeds', {
      name: targetName,
      description: 'search target',
      filter_days: 14,
      filter_type: 'all',
      auth_type: 'api_key',
    }, { token: owner.token, familyId: family.id });
    expect(targetRes.status).toBe(201);

    await browserLogin(page, owner.username, owner.password);
    await enterFamilyViaUi(page, familyName);
    await page.goto('/family/ics');

    const cards = page.getByTestId('ics-feed-card');
    const search = page.getByTestId('ics-search');
    await expect(cards).toHaveCount(10, { timeout: 15000 });
    await expect(page.getByTestId('ics-page-next')).toBeEnabled();

    const scrollMetrics = await page.evaluate(() => {
      const pageScroller = document.querySelector('.page-scroll') as HTMLElement;
      const list = document.querySelector('[data-testid="ics-list"]') as HTMLElement;
      return {
        pageScrollHeight: pageScroller.scrollHeight,
        pageClientHeight: pageScroller.clientHeight,
        listScrollHeight: list.scrollHeight,
        listClientHeight: list.clientHeight,
      };
    });
    expect(scrollMetrics.pageScrollHeight).toBeLessThanOrEqual(scrollMetrics.pageClientHeight + 1);
    expect(scrollMetrics.listScrollHeight).toBeGreaterThan(scrollMetrics.listClientHeight);

    await page.getByTestId('ics-page-next').click();
    await expect(cards).toHaveCount(3);
    await expect(page.getByTestId('ics-page-next')).toBeDisabled();

    await search.fill(targetName);
    await expect(cards).toHaveCount(1);
    await expect(cards.first()).toContainText(targetName);
    await expect(page.getByTestId('ics-page-next')).toHaveCount(0);

    await search.fill('no-such-ics-subscription');
    await expect(cards).toHaveCount(0);
    await expect(page.getByText('未找到匹配的订阅')).toBeVisible();

    await search.fill('');
    await expect(cards).toHaveCount(10);
    await expect(page.getByTestId('ics-page-1')).toHaveClass(/bg-primary/);
  });
});
