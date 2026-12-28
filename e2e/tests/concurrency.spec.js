import { test, expect } from '@playwright/test';
import { apiCreate, apiPublish, apiPut, apiGetWithToken, signIn } from './helpers.js';

test('two editors: stale publish, discard and restore do not overwrite an unseen draft', async ({ browser, page, request }) => {
  const created = await apiCreate(request, 'articles', { title: 'Start title' });
  const id = created.id;
  await apiPublish(request, 'articles', id);

  const otherCtx = await browser.newContext();
  const other = await otherCtx.newPage();
  await signIn(other);

  // Page 1 and Page 2 both opened the published record. Another editor saves a newer draft via API.
  await signIn(page);
  await page.goto(`/admin/articles/${id}`);
  await other.goto(`/admin/articles/${id}`);

  await apiPut(request, 'articles', id, { title: 'Newer by other editor' });

  // Stale Unpublish (posts to publish-form, /unpublish) must be refused and keep it published.
  await other.locator('form.publish-form[action$="/unpublish"]').evaluate((f) => f.requestSubmit());
  await expect(other).toHaveURL(/held=stale/);
  let state = await apiGetWithToken(request, 'articles', id);
  expect(state.body.published).toBe(true);
  expect(state.body.data.title).toBe('Newer by other editor');

  // Stale Discard must not discard the newer draft.
  await other.goto(`/admin/articles/${id}`);
  await apiPut(request, 'articles', id, { title: 'Second newer draft' });
  await other.locator('form.discard-form').evaluate((f) => f.requestSubmit());
  await expect(other).toHaveURL(/held=stale/);
  state = await apiGetWithToken(request, 'articles', id);
  expect(state.body.data.title).toBe('Second newer draft');

  // Stale Restore from Revisions page must not replace the newer draft.
  await other.goto(`/admin/articles/${id}/revisions`);
  await expect(other.locator('.restore-form').first()).toBeVisible();
  await apiPut(request, 'articles', id, { title: 'Third draft before restore' });
  await other.locator('.restore-form').first().evaluate((f) => f.requestSubmit());
  await expect(other).toHaveURL(/held=stale/);
  state = await apiGetWithToken(request, 'articles', id);
  expect(state.body.data.title).toBe('Third draft before restore');

  // Sanity: a non-stale publish after reload still works (our own current pin).
  await page.goto(`/admin/articles/${id}`);
  await page.locator('form.publish-form[action$="/publish"]').evaluate((f) => f.requestSubmit());
  await expect(page).toHaveURL(new RegExp(`/admin/articles/${id}(\\?.*)?$`));
  state = await apiGetWithToken(request, 'articles', id);
  expect(state.body.published).toBe(true);
  expect(state.body.data.title).toBe('Third draft before restore');

  await otherCtx.close();
});
