import { test, expect } from '@playwright/test';
import { apiCreate, apiPublish, signIn, uniqueTitle } from './helpers.js';

test('an article picks an author and keeps the choice after saving', async ({ page }) => {
  await signIn(page);
  const author = uniqueTitle('Author');
  await page.goto('/admin/authors/new');
  await page.locator('input[name="name"]').fill(author);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/authors\/[^/]+$/);

  await page.goto('/admin/articles/new');
  await page.locator('input[name="title"]').fill(uniqueTitle('Picked'));
  const picker = page.locator('[data-reference-picker][data-reference-type="authors"]');
  await picker.locator('.reference-search').fill(author);
  await picker.locator('[role=option]', { hasText: author }).click();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/articles\/[^/]+$/);
  await expect(page.locator('[data-reference-picker][data-reference-type="authors"] .reference-search')).toHaveValue(author);
});

test('an author can be created in the drawer and selected while the article keeps its unsaved title', async ({ page }) => {
  await signIn(page);
  const author = uniqueTitle('Inline');
  await page.goto('/admin/articles/new');
  const title = uniqueTitle('Draft with inline author');
  await page.locator('input[name="title"]').fill(title);
  await page.locator('[data-reference-picker][data-reference-type="authors"] .reference-inline-action', { hasText: 'New' }).click();
  const drawer = page.locator('dialog[data-record-drawer]');
  await expect(drawer).toBeVisible();
  await drawer.locator('input[name="name"]').fill(author);
  await drawer.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(drawer).toBeHidden();
  await expect(page.locator('input[name="title"]')).toHaveValue(title);
  await expect(page.locator('[data-reference-picker][data-reference-type="authors"] .reference-search')).toHaveValue(author);
});

test('a chosen author is edited in the drawer and the picker shows the new name', async ({ page }) => {
  await signIn(page);
  const author = uniqueTitle('Editable');
  const renamed = uniqueTitle('Renamed');
  await page.goto('/admin/authors/new');
  await page.locator('input[name="name"]').fill(author);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/authors\/[^/]+$/);

  await page.goto('/admin/articles/new');
  const picker = page.locator('[data-reference-picker][data-reference-type="authors"]');
  await picker.locator('.reference-search').fill(author);
  await picker.locator('[role=option]', { hasText: author }).click();
  await picker.locator('.reference-inline-action', { hasText: 'Edit' }).click();
  const drawer = page.locator('dialog[data-record-drawer]');
  await expect(drawer).toBeVisible();
  await expect(drawer.locator('input[name="name"]')).toHaveValue(author);
  await drawer.getByLabel(/^Name/).fill(renamed);
  await drawer.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(drawer).toBeHidden();
  await expect(picker.locator('.reference-search')).toHaveValue(renamed);
});

test('fields in the drawer keep their labels when the page has fields of the same name', async ({ page, request }) => {
  const other = await apiCreate(request, 'articles', { title: uniqueTitle('Behind') });
  await signIn(page);
  await page.goto(`/admin/articles/${other.id}`);
  // The form of another article, as a relation to the same type would open it.
  await page.evaluate(id => document.dispatchEvent(new CustomEvent('umlaut:open-record-drawer', { detail: { url: `/admin/records/${id}/drawer/edit` } })), other.id);
  const drawer = page.locator('dialog[data-record-drawer]');
  await expect(drawer.getByLabel(/^Title/)).toHaveAttribute('name', 'title');
  const repeated = await page.evaluate(() => {
    const ids = [...document.querySelectorAll('[id]')].map(element => element.id);
    return ids.filter((id, i) => ids.indexOf(id) !== i);
  });
  expect(repeated).toEqual([]);
});

test('a shared block marks a chosen record that is not public', async ({ page, request }) => {
  const [draft, live] = [uniqueTitle('Draft offer'), uniqueTitle('Live offer')];
  await apiCreate(request, 'ctas', { title: draft });
  await apiPublish(request, 'ctas', (await apiCreate(request, 'ctas', { title: live })).id);
  await signIn(page);
  await page.goto('/admin/pages/new');
  await page.locator('input[name="title"]').fill(uniqueTitle('Shared'));
  await page.getByRole('button', { name: 'Add Shared call to action', exact: true }).click();
  const field = page.locator('fieldset[data-field="sections.0.item"]');
  const mark = field.getByText('Not public', { exact: true });
  const pickRecord = async title => {
    await field.locator('.reference-search').fill(title);
    await field.locator('[role=option]', { hasText: title }).click();
  };
  await expect(mark).toBeHidden();
  await pickRecord(draft);
  await expect(mark).toBeVisible();
  await pickRecord(live);
  await expect(mark).toBeHidden();
  await pickRecord(draft);
  await page.getByRole('button', { name: 'Save', exact: true }).first().click();
  await expect(page).toHaveURL(/\/admin\/pages\/[^/]+$/);
  await expect(mark).toBeVisible();
  await field.locator('.reference-clear').click();
  await expect(mark).toBeHidden();
});
