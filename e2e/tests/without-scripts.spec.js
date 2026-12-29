import { test, expect } from '@playwright/test';
import { apiCreate, apiGetWithToken, signIn, uniqueTitle } from './helpers.js';

test.use({ javaScriptEnabled: false });

const text = value => ({ type: 'paragraph', content: [{ type: 'text', text: value }] });
const cell = (type, value) => ({ type, content: [text(value)] });
const table = {
  type: 'table',
  content: [
    { type: 'tableRow', content: [cell('tableHeader', 'Ticket')] },
    { type: 'tableRow', content: [cell('tableCell', 'Standard')] },
  ],
};

// ADR 0081: some fields cannot be edited without JavaScript, but a save must not lose them.
test('a save without scripts changes only the edited field', async ({ page, request }) => {
  const author = await apiCreate(request, 'authors', { name: uniqueTitle('Author') });
  const categories = [];
  for (const name of ['First', 'Second']) {
    categories.push((await apiCreate(request, 'categories', { name: uniqueTitle(name) })).id);
  }
  const records = {
    articles: {
      author: author.id,
      categories,
      channels: ['web', 'social'],
      body: { type: 'doc', content: [text('Formatted')] },
      prices: { type: 'doc', content: [table] },
    },
    pages: {
      sections: [
        { type: 'hero', heading: 'Welcome', author: author.id },
        { type: 'prose', body: { type: 'doc', content: [text('In a section')] } },
      ],
    },
  };
  await signIn(page);
  for (const [type, data] of Object.entries(records)) {
    const { id } = await apiCreate(request, type, { ...data, title: uniqueTitle('Before') });
    const before = (await apiGetWithToken(request, type, id)).body.data;
    await page.goto(`/admin/${type}/${id}`);
    await expect(page.locator('noscript p')).toContainText('JavaScript is off');
    await expect(page.locator('noscript p')).toBeVisible();
    const title = uniqueTitle('After');
    await page.locator('input[name="title"]').fill(title);
    await page.getByRole('button', { name: 'Save', exact: true }).first().click();
    const after = (await apiGetWithToken(request, type, id)).body.data;
    expect(after).toMatchObject({ ...before, title });
  }
});
