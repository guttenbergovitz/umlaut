import { test, expect } from '@playwright/test';
import { signIn } from './helpers.js';

test('the schema page lists the loaded types and their relation targets', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/schema');
  await expect(page.locator('#schema-articles')).toBeVisible();
  await expect(page.getByText('relation → authors')).toBeVisible();
});
