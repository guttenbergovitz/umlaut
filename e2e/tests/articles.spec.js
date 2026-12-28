import { test, expect } from '@playwright/test';
import { signIn, uniqueTitle } from './helpers.js';

test('an article is created, published, edited and moved to trash', async ({ page }) => {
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
  await page.getByRole('button', { name: 'Move to trash', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/articles\/trash$/);
  await expect(page.getByText(edited).first()).toBeVisible();
  await page.goto('/admin/articles?pattern=all');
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

test('a list reads through an access pattern and finds records by title', async ({ page }) => {
  await signIn(page);
  const token = uniqueTitle('Listed');
  const other = uniqueTitle('Unrelated');
  for (const title of [token, other]) {
    await page.goto('/admin/articles/new');
    await page.locator('input[name="title"]').fill(title);
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page).toHaveURL(/\/admin\/articles\/[^/]+$/);
  }

  await page.goto('/admin/articles?pattern=all');
  await expect(page.locator('select[name="pattern"]')).toBeVisible();
  // ADR 0063: the panel finds titles by any part of the text, while the API list itself has no q param.
  const search = page.getByRole('searchbox', { name: 'Search by title' });
  await expect(search).toBeVisible();
  await search.fill(token.slice(-8));
  const box = page.locator('.title-search');
  await expect(box.getByRole('link', { name: token, exact: true })).toBeVisible();
  await expect(box.getByRole('link', { name: other, exact: true })).toHaveCount(0);
});
