import { test, expect } from '@playwright/test';
import { signIn, uniqueTitle } from './helpers.js';

test('the command palette finds a record and never reports itself unavailable', async ({ page }) => {
  await signIn(page);
  const title = uniqueTitle('Palette article');
  await page.goto('/admin/articles/new');
  await page.locator('input[name="title"]').fill(title);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/articles\/[^/]+$/);
  const id = new URL(page.url()).pathname.split('/').pop();

  await page.locator('[data-command-open]').first().click();
  const palette = page.locator('#command-palette');
  await expect(palette).toBeVisible();
  // The palette finds a record by its ID; it does not search record text (ADR 0052).
  await palette.locator('[data-command-input]').fill(id);
  await expect(palette.getByText(title)).toBeVisible();
  await expect(palette.getByText('Search unavailable.')).toHaveCount(0);
});
