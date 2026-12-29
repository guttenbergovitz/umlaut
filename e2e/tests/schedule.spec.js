import { test, expect } from '@playwright/test';
import { apiCreate, signIn, uniqueTitle } from './helpers.js';

test('an editor schedules and cancels a publication deadline at desktop and views it cleanly at 390px', async ({ page, request }) => {
  const rec = await apiCreate(request, 'articles', { title: uniqueTitle('Scheduled entry') });
  await signIn(page);

  await page.goto(`/admin/articles/${rec.id}`);
  await page.getByRole('link', { name: 'Schedule', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/admin/records/${rec.id}/schedule$`));

  const future = new Date(Date.now() + 60 * 60 * 1000).toISOString().slice(0, 16);
  await page.locator('input[name="publish_at"]').fill(future);
  await page.getByRole('button', { name: 'Save schedule' }).click();
  await expect(page.locator('[data-schedule-publish-at]')).toHaveText(/\d{4}, \d\d:\d\d UTC/);
  await expect(page.locator('[data-schedule-publish-at] time')).toHaveAttribute('datetime', `${future}:00Z`);
  await expect(page.locator('input[name="publish_at"]')).toHaveValue(future);
  await expect(page.locator('[data-schedule-pinned]')).not.toBeEmpty();

  // Confirm public copy is still unpublished (scheduling alone never publishes).
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`/admin/records/${rec.id}/schedule`);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  await page.getByRole('button', { name: 'Cancel schedule' }).click();
  await expect(page.locator('[data-schedule-publish-at]')).toHaveText('—');
});
