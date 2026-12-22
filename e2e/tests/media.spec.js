import { test, expect } from '@playwright/test';
import { signIn, uniqueTitle } from './helpers.js';

// A 200 × 100 PNG made in the browser, so the upload is a real image of known size.
async function pngBytes(page) {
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

async function uploadImage(page, title) {
  await page.goto('/admin/media/upload');
  await page.locator('input[name="title"]').fill(title);
  await page.locator('input[name="file"]').setInputFiles({
    name: 'pic.png',
    mimeType: 'image/png',
    buffer: await pngBytes(page),
  });
  await expect(page).toHaveURL(/\/admin\/media\/[^/]+$/);
}

test('an uploaded image shows its preview and its focal point can be set by clicking it', async ({ page }) => {
  await signIn(page);
  await uploadImage(page, uniqueTitle('Pic'));

  const img = page.locator('[data-focal-picker] img');
  await expect(img).toHaveJSProperty('complete', true);
  await expect.poll(() => img.evaluate(el => el.naturalWidth)).toBe(200);

  const picker = page.locator('[data-focal-picker]');
  const box = await picker.boundingBox();
  await page.mouse.click(box.x + box.width * 0.25, box.y + box.height * 0.75);
  await expect.poll(() => page.locator('input[name="focal_x"]').inputValue()).toMatch(/^0\.2[0-9]{2}$/);
  await expect.poll(() => page.locator('input[name="focal_y"]').inputValue()).toMatch(/^0\.7[0-9]{2}$/);
});

test('the crop box is dragged out, saved, and kept after reload; file fields are read-only', async ({ page }) => {
  await signIn(page);
  await uploadImage(page, uniqueTitle('Crop'));
  const picker = page.locator('[data-focal-picker]');
  await page.locator('[data-media-mode="crop"]').click();
  const box = await picker.boundingBox();
  await page.mouse.move(box.x + box.width * 0.1, box.y + box.height * 0.2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width * 0.6, box.y + box.height * 0.8, { steps: 5 });
  await page.mouse.up();
  await expect.poll(() => page.locator('input[name="crop_x"]').inputValue()).toMatch(/^0\.0[89][0-9]$|^0\.1[01][0-9]$/);
  await expect.poll(() => page.locator('input[name="crop_w"]').inputValue()).toMatch(/^0\.4[89][0-9]$|^0\.5[01][0-9]$/);
  await expect(page.locator('[data-crop-rect]')).toBeVisible();

  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/media\/[^/]+$/);
  const saved = await page.locator('input[name="crop_x"]').inputValue();
  await page.reload();
  await expect(page.locator('input[name="crop_x"]')).toHaveValue(saved);
  await expect(page.locator('input[name="mime"]')).toHaveAttribute('readonly', '');
});
