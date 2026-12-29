import { test, expect } from '@playwright/test';
import { apiCreate, apiPublish, signIn, uniqueTitle } from './helpers.js';

test('an editor builds a menu with a page, an address and a level below, and publishes it', async ({ page, request }) => {
  const title = uniqueTitle('Offer');
  const target = await apiCreate(request, 'pages', { title });
  await signIn(page);

  // The first visit creates the singleton.
  await page.goto('/admin/main_menu');
  await expect(page).toHaveURL(/\/admin\/main_menu\/new$/);
  await page.getByRole('button', { name: 'Add item', exact: true }).click();
  await page.locator('input[name="items.0.label.en"]').fill('Offer');
  await page.locator('input[name="items.0.label.pl"]').fill('Oferta');
  await page.locator('select[name="items.0.link"]').selectOption({ label: 'Pages' });
  await expect(page.locator('input[name="items.0.url"]')).toBeHidden();
  const picker = page.locator('[data-menu-kind="type:pages"]');
  await picker.locator('.reference-search').fill(title);
  await picker.locator('[role=option]', { hasText: title }).click();

  await page.getByRole('button', { name: 'Add item', exact: true }).click();
  await page.locator('input[name="items.1.label.en"]').fill('Contact');
  await page.locator('select[name="items.1.link"]').selectOption('url');
  await page.locator('input[name="items.1.url"]').fill('/contact');

  // The keyboard alone moves an item under the one above it.
  await page.getByRole('button', { name: /^Move under the item above: 2 / }).press('Enter');
  // It cannot go further in, so the item itself has the focus.
  await expect(page.locator('summary', { hasText: '1.1 Contact → /contact' })).toBeFocused();
  await expect(page.locator('summary', { hasText: `1 Offer → ${title}` })).toContainText('Not public');
  if (process.env.E2E_SHOTS) await page.screenshot({ path: `${process.env.E2E_SHOTS}/menu-desktop.png`, fullPage: true });

  // Out and in again.
  await page.getByRole('button', { name: /^Move out one level: 1\.1 / }).press('Enter');
  await page.getByRole('button', { name: /^Move under the item above: 2 / }).press('Enter');

  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  if (process.env.E2E_SHOTS) await page.screenshot({ path: `${process.env.E2E_SHOTS}/menu-phone.png`, fullPage: true });
  await page.setViewportSize({ width: 1280, height: 800 });

  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/main_menu\/(?!new)[^/]+$/);
  const id = new URL(page.url()).pathname.split('/').pop();
  await apiPublish(request, 'pages', target.id);
  await page.locator('button[data-publish]:visible').first().click();
  await expect.poll(async () => (await request.get(`/api/v1/main_menu/${id}`)).status()).toBe(200);
  const menu = await (await request.get(`/api/v1/main_menu/${id}`)).json();
  expect(menu.data.items).toEqual([{
    label: { en: 'Offer', pl: 'Oferta' },
    record: { type: 'pages', id: target.id },
    children: [{ label: 'Contact', url: '/contact' }],
  }]);
  await page.reload();
  await expect(page.locator('summary', { hasText: 'Not public' })).toHaveCount(0);
});
