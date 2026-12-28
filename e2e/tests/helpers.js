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

export const apiToken = 'e2e-api-token-0123456789abcdef0123456789';
const bearer = { Authorization: `Bearer ${apiToken}` };

export async function signInAs(page, userLogin, userPassword) {
  await page.goto('/admin/login');
  await page.locator('input[name="login"]').fill(userLogin);
  await page.locator('input[name="password"]').fill(userPassword);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/?$/);
}

export async function createUser(request, userLogin, role) {
  const res = await request.post('/api/v1/users', {
    headers: bearer,
    data: { login: userLogin, password: 'e2e-user-password-123', role },
  });
  if (!res.ok()) {
    throw new Error(`create user ${userLogin} failed: ${res.status()} ${await res.text()}`);
  }
  return res.json();
}

export async function apiCreate(request, type, data) {
  const res = await request.post(`/api/v1/${type}`, { headers: bearer, data });
  if (!res.ok()) {
    throw new Error(`create ${type} failed: ${res.status()} ${await res.text()}`);
  }
  return res.json();
}

export async function apiPublish(request, type, id) {
  const res = await request.post(`/api/v1/${type}/${id}/publish`, { headers: bearer });
  if (!res.ok()) {
    throw new Error(`publish ${type}/${id} failed: ${res.status()} ${await res.text()}`);
  }
  return res.json();
}

export async function apiPut(request, type, id, data) {
  const res = await request.put(`/api/v1/${type}/${id}`, { headers: bearer, data });
  if (!res.ok()) {
    throw new Error(`update ${type}/${id} failed: ${res.status()} ${await res.text()}`);
  }
  return res.json();
}

export async function apiGetWithToken(request, type, id) {
  const res = await request.get(`/api/v1/${type}/${id}`, { headers: bearer });
  return { status: res.status(), body: res.ok() ? await res.json() : null };
}

export async function pngBytes(page) {
  const dataURL = await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 200;
    canvas.height = 100;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#3366cc';
    ctx.fillRect(0, 0, 200, 100);
    return canvas.toDataURL('image/png');
  });
  return Buffer.from(dataURL.split(',')[1], 'base64');
}

export async function uploadImage(page, title) {
  await page.goto('/admin/media/upload');
  await page.locator('input[name="title"]').fill(title);
  await page.locator('input[name="file"]').setInputFiles({
    name: 'pic.png',
    mimeType: 'image/png',
    buffer: await pngBytes(page),
  });
  await expect(page).toHaveURL(/\/admin\/media\/[^/]+$/);
  return new URL(page.url()).pathname.split('/').pop();
}

