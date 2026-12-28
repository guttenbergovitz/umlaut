import { test, expect } from '@playwright/test';
import { apiCreate, apiPublish, signIn } from './helpers.js';

test.use({ viewport: { width: 390, height: 844 } });

test('on a 390px screen menu works, sections do not overflow horizontally and fixed bars do not cover a focused field', async ({ page, request }) => {
  const rec = await apiCreate(request, 'pages', {
    title: 'Mobile landing',
    sections: [
      { type: 'hero', heading: 'First section heading' },
      { type: 'hero', heading: 'Second section heading' },
    ],
  });
  await apiPublish(request, 'pages', rec.id);

  await signIn(page);
  await page.goto(`/admin/pages/${rec.id}`);
  const secondEntry = page.locator('details.entry').nth(1);
  await secondEntry.locator('summary').click();
  await expect(page.locator('input[name="sections.1.heading"]')).toBeVisible();

  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  // Open and close the navigation drawer via its summary toggle.
  await page.locator('summary.admin-navigation-toggle').click();
  const navLink = page.getByRole('link', { name: 'Pages', exact: true }).first();
  await expect(navLink).toBeVisible();
  await page.locator('summary.admin-navigation-toggle').click();

  // Scroll the second section's input into view and verify it is hit-testable (not under fixed Save bar).
  const input = page.locator('input[name="sections.1.heading"]');
  await input.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  await input.focus();
  const hitOk = await input.evaluate((el) => {
    const r = el.getBoundingClientRect();
    const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
    return (hit === el || el.contains(hit)) && r.top >= 0 && r.bottom <= window.innerHeight;
  });
  expect(hitOk).toBe(true);
});
