import { test, expect } from '@playwright/test';
import { signIn, login } from './helpers.js';

test('a wrong password stays on the sign-in page', async ({ page }) => {
  await page.goto('/admin/login');
  await page.locator('input[name="login"]').fill(login);
  await page.locator('input[name="password"]').fill('not-the-password');
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/login/);
  await expect(page.getByText(/sign-in|invalid|wrong/i).first()).toBeVisible();
});

test('the administrator signs in and sees the dashboard', async ({ page }) => {
  await signIn(page);
  await expect(page.getByText(`Signed in as ${login}`)).toBeVisible();
  await expect(page.locator('[data-type="articles"]')).toBeVisible();
});

test('a signed-out visitor is sent to sign in', async ({ page }) => {
  await page.goto('/admin/articles');
  await expect(page).toHaveURL(/\/admin\/login/);
});
