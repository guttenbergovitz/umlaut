import { test, expect } from '@playwright/test';
import { signIn, uniqueTitle } from './helpers.js';

test('an article is created, published, edited and deleted', async ({ page }) => {
  await signIn(page);
  const title = uniqueTitle('Flow article');

  await page.goto('/admin/articles/new');
  await page.locator('input[name="title"]').fill(title);
  await page.locator('textarea[name="summary"]').fill('A short summary.');
  await page.locator('select[name="status"]').selectOption('review');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/articles\/[^/]+$/);
  await expect(page.locator('input[name="title"]')).toHaveValue(title);

  // Publishing changes the status control and the list count, not the saved fields.
  await page.getByRole('button', { name: 'Publish', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Unpublish', exact: true })).toBeVisible();

  const edited = `${title} (edited)`;
  await page.locator('input[name="title"]').fill(edited);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('input[name="title"]')).toHaveValue(edited);

  page.once('dialog', (d) => d.accept());
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/articles\/?(\?.*)?$/);
  await page.goto(`/admin/articles?q=${encodeURIComponent(edited)}`);
  await expect(page.getByText(edited)).toHaveCount(0);
});

test('an invalid article shows the field error and keeps the typed values', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/articles/new');
  await page.locator('textarea[name="summary"]').fill('Kept summary');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.locator('textarea[name="summary"]')).toHaveValue('Kept summary');
  await expect(page.getByText(/title/i).first()).toBeVisible();
});

test('the list search narrows records to the typed text', async ({ page }) => {
  await signIn(page);
  const needle = uniqueTitle('Searchable');
  await page.goto('/admin/articles/new');
  await page.locator('input[name="title"]').fill(needle);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/articles\/[^/]+$/);

  await page.goto('/admin/articles');
  await page.locator('input[name="q"]').fill(needle.toLowerCase());
  await page.locator('form.ui-filter-bar').getByRole('button', { name: 'Apply', exact: true }).click();
  await expect(page.getByText(needle)).toBeVisible();
  await expect(page.locator('input[name="q"]')).toHaveValue(needle.toLowerCase());
});
