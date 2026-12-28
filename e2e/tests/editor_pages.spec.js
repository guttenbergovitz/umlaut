import { test, expect } from '@playwright/test';
import { createUser, uploadImage, apiCreate, apiPublish, signInAs, uniqueTitle } from './helpers.js';

test('an editor builds a section with image and relation on a new page, then edits the published page safely', async ({ page, request }) => {
  // Admin fixtures prepared through real flows: an uploaded published image and a published author.
  await signInAs(page, 'tester', 'e2e-test-password');
  const imageTitle = uniqueTitle('Hero pic');
  const mediaId = await uploadImage(page, imageTitle);
  await apiPublish(request, 'media', mediaId);
  const author = await apiCreate(request, 'authors', { name: uniqueTitle('Author') });
  await apiPublish(request, 'authors', author.id);

  const login = `ed${Math.random().toString(36).slice(2, 9)}`;
  await createUser(request, login, 'editor');

  const editorCtx = await page.context().browser().newContext();
  const ed = await editorCtx.newPage();
  await signInAs(ed, login, 'e2e-user-password-123');

  await ed.goto('/admin/pages/new');
  const title = uniqueTitle('Landing page');
  await ed.locator('input[name="title"]').fill(title);

  const sections = ed.locator('fieldset[data-field="sections"]');
  await sections.getByRole('button', { name: 'Add Hero', exact: true }).click();
  await expect(ed.locator('input[name="sections.0.heading"]')).toBeVisible();

  await ed.locator('input[name="sections.0.heading"]').fill('Hero heading from editor');

  const picField = ed.locator('fieldset[data-field="sections.0.picture"]');
  await picField.locator('input.reference-search').fill(imageTitle);
  await ed.locator('[role="option"]').filter({ hasText: imageTitle }).first().click();
  await expect(picField.locator('input[data-reference-value]')).toHaveValue(mediaId);

  const authorField = ed.locator('fieldset[data-field="sections.0.author"]');
  await authorField.locator('input.reference-search').fill(author.data.name);
  await ed.locator('[role="option"]').filter({ hasText: author.data.name }).first().click();
  await expect(authorField.locator('input[data-reference-value]')).toHaveValue(author.id);

  await ed.getByRole('button', { name: 'Save', exact: true }).first().click();
  await expect(ed).toHaveURL(/\/admin\/pages\/[^/]+$/);
  const id = new URL(ed.url()).pathname.split('/').pop();

  // Publish the draft page.
  await ed.locator('button[data-publish]:visible').first().click();
  await expect.poll(async () => (await (await request.get(`/api/v1/pages/${id}`)).json()).published).toBe(true);

  const publicBefore = await (await request.get(`/api/v1/pages/${id}`)).json();
  expect(publicBefore.data.sections[0].heading).toBe('Hero heading from editor');
  expect(publicBefore.data.sections[0].picture).toBe(mediaId);
  expect(publicBefore.data.sections[0].author).toBe(author.id);

  // Edit the already-published page: draft change must NOT alter public read until published.
  await ed.goto(`/admin/pages/${id}`);
  await ed.locator('input[name="sections.0.heading"]').fill('Edited heading on published page');
  await ed.getByRole('button', { name: 'Save', exact: true }).first().click();
  await expect(ed.locator('input[name="sections.0.heading"]')).toHaveValue('Edited heading on published page');

  const stillLive = await (await request.get(`/api/v1/pages/${id}`)).json();
  expect(stillLive.data.sections[0].heading).toBe('Hero heading from editor');

  await ed.locator('button[data-publish]:visible').first().click();
  await expect.poll(async () => (await (await request.get(`/api/v1/pages/${id}`)).json()).data.sections[0].heading).toBe('Edited heading on published page');

  await editorCtx.close();
});
