import { expect, type Page } from '@playwright/test';

/** Login through the browser UI and wait for the redirect away from /login. */
export async function browserLogin(page: Page, username: string, password: string) {
  await page.goto('/login');
  await page.locator('[data-testid="login-username"]').fill(username);
  await page.locator('[data-testid="login-password"]').fill(password);
  await page.locator('[data-testid="login-submit"]').click();
  await page.waitForURL((url) => !url.pathname.includes('/login'), { timeout: 15000 });
}

/** Enter a specific family card from /families and land in the family workspace. */
export async function enterFamilyViaUi(page: Page, familyName: string) {
  await page.goto('/families');
  await expect(page.getByRole('heading', { name: '家庭管理' })).toBeVisible({ timeout: 15000 });
  const card = page.locator('[data-testid="family-card"]').filter({ hasText: familyName }).first();
  await expect(card).toBeVisible({ timeout: 15000 });
  await card.locator('[data-testid="family-enter-btn"]').click();
  await page.waitForURL(/\/family(?:$|\/|\?)/, { timeout: 15000 });
}

/** Click a family workspace sidebar navigation item by tab id. */
export async function openFamilyTab(page: Page, tabId: string) {
  await page.locator(`[data-testid="family-nav-${tabId}"]`).click();
}

/** Click the destructive confirmation button in the shared confirm modal. */
export async function confirmDialog(page: Page) {
  await page.locator('.modal-overlay .btn-danger').last().click();
}

/** Wait until an API/DB predicate becomes true. */
export async function expectEventually<T>(
  fn: () => T | Promise<T>,
  predicate: (value: T) => boolean,
  timeout = 15000,
) {
  const started = Date.now();
  let last: T;
  while (Date.now() - started < timeout) {
    last = await fn();
    if (predicate(last)) return last;
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(`Condition not met within ${timeout}ms; last value: ${JSON.stringify(last!)}`);
}
