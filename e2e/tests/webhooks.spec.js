import { test, expect } from '@playwright/test';
import { signIn } from './helpers.js';

test('admin sees the read-only webhook delivery page and its menu link, with no URLs', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/audit');
  await page.getByRole('link', { name: 'Webhooks' }).click();
  await expect(page).toHaveURL(/\/admin\/webhooks$/);
  await expect(page.getByRole('heading', { name: 'Webhook deliveries' })).toBeVisible();
  await expect(page.getByText(/defined in configuration/)).toBeVisible();
  await expect(page.locator('main form[method="post"], article form[method="post"]')).toHaveCount(0);
});
