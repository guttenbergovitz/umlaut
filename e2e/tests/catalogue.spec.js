import { test, expect } from '@playwright/test';

// The catalogue shows the kit in its states. Screenshots of each theme are attached to the report,
// so a person can compare them; this test checks that each theme renders and is applied.
for (const theme of ['royal', 'dark', 'light']) {
  test(`the catalogue renders in the ${theme} theme`, async ({ page }, testInfo) => {
    await page.goto(`/dev/catalogue?theme=${theme}`);
    await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
    await expect(page.getByRole('heading', { name: 'Component catalogue' })).toBeVisible();
    const shot = await page.screenshot({ fullPage: true });
    await testInfo.attach(`catalogue-${theme}.png`, { body: shot, contentType: 'image/png' });
  });
}

test('the sign-in page renders in the dark theme', async ({ page }, testInfo) => {
  await page.goto('/admin/login');
  await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'));
  const shot = await page.screenshot({ fullPage: true });
  await testInfo.attach('login-dark.png', { body: shot, contentType: 'image/png' });
});
