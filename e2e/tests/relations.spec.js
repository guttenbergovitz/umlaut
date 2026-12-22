import { test, expect } from '@playwright/test';
import { signIn, uniqueTitle } from './helpers.js';

test('an article picks an author and keeps the choice after saving', async ({ page }) => {
  await signIn(page);
  const author = uniqueTitle('Author');
  await page.goto('/admin/authors/new');
  await page.locator('input[name="name"]').fill(author);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/authors\/[^/]+$/);

  await page.goto('/admin/articles/new');
  await page.locator('input[name="title"]').fill(uniqueTitle('Picked'));
  await page.locator('select[name="author"]').selectOption({ label: author });
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/articles\/[^/]+$/);
  await expect(page.locator('select[name="author"] option:checked')).toHaveText(author);
});

test('an author can be created inline and selected in the same form', async ({ page }) => {
  await signIn(page);
  const author = uniqueTitle('Inline');
  await page.goto('/admin/articles/new');
  const title = uniqueTitle('Draft with inline author');
  await page.locator('input[name="title"]').fill(title);
  await page.locator('details.new-related summary').click();
  await page.locator('input[name="author__new.name"]').fill(author);
  await page.getByRole('button', { name: 'Create and select', exact: true }).click();
  await expect(page.locator('input[name="title"]')).toHaveValue(title);
  await expect(page.locator('select[name="author"] option:checked')).toHaveText(author);
});
