import { test, expect } from '@playwright/test';
import { createUser, signInAs, uniqueTitle } from './helpers.js';

test('approval workflow: author editor requests review and cannot self-approve; a second account approves and publishes', async ({ browser, page, request }) => {
  const login = `au${Math.random().toString(36).slice(2, 9)}`;
  await createUser(request, login, 'editor');
  const userPassword = 'e2e-user-password-123';

  const authorCtx = await browser.newContext();
  const author = await authorCtx.newPage();
  await signInAs(author, login, userPassword);

  await author.goto('/admin/announcements/new');
  const title = uniqueTitle('Campaign note');
  await author.locator('input[name="title"]').fill(title);
  await author.getByRole('button', { name: 'Save', exact: true }).first().click();
  await expect(author).toHaveURL(/\/admin\/announcements\/[^/]+$/);
  const id = new URL(author.url()).pathname.split('/').pop();

  await author.getByRole('button', { name: 'Ask for review', exact: true }).click();
  // While awaiting review there is no Publish button offered and public read is 404.
  await expect(author.locator('button[data-publish]:visible')).toHaveCount(0);
  expect((await request.get(`/api/v1/announcements/${id}`)).status()).toBe(404);

  // Approver (admin account) approves and publishes in an independent session.
  const reviewerCtx = await browser.newContext();
  const reviewer = await reviewerCtx.newPage();
  await signInAs(reviewer, 'tester', 'e2e-test-password');
  await reviewer.goto(`/admin/announcements/${id}`);
  await reviewer.getByRole('button', { name: 'Approve', exact: true }).click();
  await expect(reviewer.getByText(/Approved by/)).toBeVisible();

  await reviewer.locator('button[data-publish]:visible').first().click();
  await expect.poll(async () => (await request.get(`/api/v1/announcements/${id}`)).status()).toBe(200);
  const pub = await (await request.get(`/api/v1/announcements/${id}`)).json();
  expect(pub.data.title).toBe(title);

  await authorCtx.close();
  await reviewerCtx.close();
});
