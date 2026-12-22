import { expect } from '@playwright/test';

export const login = 'tester';
export const password = 'e2e-test-password';

// signIn opens the sign-in page and signs in as the bootstrap administrator.
export async function signIn(page) {
  await page.goto('/admin/login');
  await page.locator('input[name="login"]').fill(login);
  await page.locator('input[name="password"]').fill(password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/?$/);
}

// uniqueTitle keeps records from different tests apart in the shared store.
export function uniqueTitle(prefix) {
  return `${prefix} ${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
}
