import { test, expect } from '@playwright/test';
import { apiCreate, apiPublish, signIn, uniqueTitle } from './helpers.js';

test('translation written in the panel becomes public after publish and keeps base locale intact', async ({ page, request }) => {
  const enTitle = uniqueTitle('English guide');
  const rec = await apiCreate(request, 'articles', { title: enTitle });
  await apiPublish(request, 'articles', rec.id);

  await signIn(page);
  await page.goto(`/admin/articles/${rec.id}`);
  await page.getByRole('link', { name: 'Translate: pl' }).click();
  await page.locator('input[name="title"]').fill('Przewodnik po polsku');
  await page.getByRole('button', { name: 'Save translation', exact: true }).first().click();

  // Publish the record so all languages become public together.
  await page.goto(`/admin/articles/${rec.id}`);
  await page.locator('form.publish-form[action$="/publish"]').evaluate((f) => f.requestSubmit());

  await expect.poll(async () => {
    const res = await request.get(`/api/v1/articles/${rec.id}?locale=pl`);
    if (!res.ok()) return null;
    return (await res.json()).data.title;
  }).toBe('Przewodnik po polsku');

  const base = await (await request.get(`/api/v1/articles/${rec.id}`)).json();
  expect(base.data.title).toBe(enTitle);
});
