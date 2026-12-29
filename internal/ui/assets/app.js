// The vendored navigation is a <details> written open. Start it closed where it would cover the page.
const menu = document.querySelector('.admin-navigation');
if (menu && matchMedia('(max-width: 800px)').matches) menu.open = false;

// An error link may point at a field on a tab that is not in front.
document.addEventListener('click', event => {
  const link = event.target.closest('a[href^="#field-"]');
  const panel = link && document.getElementById(link.hash.slice(1))?.closest('[role=tabpanel][hidden]');
  if (panel) document.getElementById(panel.getAttribute('aria-labelledby')).click();
});

// Finding records by title (ADR 0063): the browser fetches the titles of a type once, keeps them for
// two minutes and searches them itself. Any change it posts drops what it kept.
const fold = text => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().replaceAll('ł', 'l');
const send = window.fetch.bind(window);
const kept = new Map();
const cutNote = 'Too many records to search them all; only the first ones were searched.';

const titlesAt = url => {
  let entry = kept.get(url);
  if (!entry || Date.now() - entry.at > 120000) {
    entry = { at: Date.now(), list: send(url, { headers: { Accept: 'application/json' } }).then(response => {
      if (!response.ok) throw new Error(response.status);
      return response.json();
    }) };
    entry.list.catch(() => kept.delete(url));
    kept.set(url, entry);
  }
  return entry.list;
};

const matching = (list, query) => {
  const wanted = fold(query.trim());
  return list.items.filter(item => fold(item.label).includes(wanted)).sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }));
};

// The pickers and the command palette are vendored scripts (ADR 0018), so their searches are answered
// here instead of being changed there.
window.fetch = async (input, init) => {
  if (init?.method && init.method !== 'GET') kept.clear();
  if (typeof input !== 'string') return send(input, init);
  const url = new URL(input, location.href);
  const query = url.searchParams.get('q')?.trim();
  if (!query) return send(input, init);
  const picker = url.pathname.match(/^\/admin\/([^/]+)\/options$/);
  if (picker) {
    const filter = url.searchParams.get('filter');
    const list = await titlesAt(`/admin/${picker[1]}/titles${filter ? `?${new URLSearchParams({ filter })}` : ''}`);
    const at = document.activeElement?.parentElement;
    if (at && list.truncated && !at.querySelector('.title-cut')) {
      at.append(Object.assign(document.createElement('p'), { className: 'field-note title-cut', textContent: cutNote }));
    }
    return Response.json(matching(list, query).slice(0, 50));
  }
  if (url.pathname !== '/admin/search') return send(input, init);
  const [response, list] = await Promise.all([send(input, init), titlesAt('/admin/titles')]);
  if (!response.ok) return response;
  const payload = await response.json();
  init?.signal?.throwIfAborted();
  const records = payload.groups.find(group => group.label === 'Records');
  const known = new Set(records.items.map(item => item.href));
  records.items = [...records.items, ...matching(list, query)
    .map(item => ({ title: item.label, href: `/admin/${item.type}/${item.id}`, meta: item.type }))
    .filter(item => !known.has(item.href))].slice(0, 20);
  return Response.json(payload);
};

// The search box above a list shows the matching records over it.
document.querySelectorAll('[data-title-search]').forEach(box => {
  const input = box.querySelector('input');
  const results = box.querySelector('ul');
  const note = text => Object.assign(document.createElement('li'), { className: 'field-note', textContent: text });
  const search = async () => {
    const query = input.value.trim();
    results.hidden = !query;
    if (!query) return;
    let list;
    try {
      list = await titlesAt(box.dataset.titleSearch);
    } catch {
      results.replaceChildren(note('Could not load the titles. Try again.'));
      return;
    }
    if (input.value.trim() !== query) return;
    const found = matching(list, query);
    const rows = found.slice(0, 20).map(item => {
      const row = document.createElement('li');
      row.append(Object.assign(document.createElement('a'), { href: `/admin/${item.type}/${item.id}`, textContent: item.label }));
      return row;
    });
    if (!found.length) rows.push(note('No record has that in its title.'));
    if (found.length > 20) rows.push(note(`${found.length - 20} more; type more to narrow them.`));
    if (list.truncated) rows.push(note(cutNote));
    results.replaceChildren(...rows);
  };
  input.addEventListener('input', search);
});

// "API JSON" shows what the API answers for the record: to you the draft, to the public the
// published version. Both are real requests, so field rules apply. Without script it is a link.
document.addEventListener('click', async (event) => {
  const link = event.target.closest('a[data-api-json]');
  if (!link || event.metaKey || event.ctrlKey || event.shiftKey) return;
  event.preventDefault();
  const make = (tag, props = {}, ...children) => {
    const element = Object.assign(document.createElement(tag), props);
    element.append(...children);
    return element;
  };
  const read = async (credentials) => {
    const response = await fetch(link.href, { credentials, headers: { Accept: 'application/json' } });
    if (response.status === 404 && credentials === 'omit') return 'Not published: the public API has nothing to give.';
    const text = await response.text();
    try { return JSON.stringify(JSON.parse(text), null, 2); } catch { return text; }
  };
  const part = (heading, text) => make('section', {}, make('h3', { textContent: heading }), make('pre', { className: 'api-json', tabIndex: 0, textContent: text }));
  const close = make('button', { type: 'button', className: 'button button-secondary' }, make('span', { textContent: 'Close' }));
  const body = make('div', { className: 'ui-dialog__body ui-stack' }, make('h2', { textContent: 'API JSON' }), make('p', { textContent: `GET ${new URL(link.href).pathname}` }));
  const dialog = make('dialog', { className: 'ui-dialog api-dialog' }, body);
  dialog.setAttribute('aria-label', 'API JSON');
  close.addEventListener('click', () => dialog.close());
  dialog.addEventListener('close', () => dialog.remove());
  document.body.append(dialog);
  dialog.showModal();
  try {
    const [draft, published] = await Promise.all([read('same-origin'), read('omit')]);
    body.append(part('Draft, as you get it', draft), part('Public', published), close);
  } catch {
    body.append(make('p', { textContent: 'The API did not answer.' }), close);
  }
});

// A menu item shows the input of the kind of link chosen for it (ADR 0077).
document.addEventListener('change', event => {
  if (!event.target.matches('[data-menu-link]')) return;
  event.target.closest('.entry-body').querySelectorAll('[data-menu-kind]').forEach(part => {
    part.hidden = part.dataset.menuKind !== event.target.value;
  });
});

// A form in the related-record drawer uses the same ids as the page behind it, so its labels and
// messages would point there. Rename them each time the drawer gets a form.
const drawerContent = document.querySelector('[data-record-drawer-content]');
if (drawerContent) {
  new MutationObserver(() => {
    const renamed = new Map();
    drawerContent.querySelectorAll('[id]:not([id^="drawer-"])').forEach(element => {
      renamed.set(element.id, `drawer-${element.id}`);
      element.id = `drawer-${element.id}`;
    });
    for (const name of ['for', 'aria-describedby', 'aria-labelledby', 'aria-controls']) {
      drawerContent.querySelectorAll(`[${name}]`).forEach(element => {
        element.setAttribute(name, element.getAttribute(name).split(' ').map(id => renamed.get(id) || id).join(' '));
      });
    }
    drawerContent.querySelectorAll('a[href^="#"]').forEach(link => {
      const id = renamed.get(link.hash.slice(1));
      if (id) link.hash = id;
    });
  }).observe(drawerContent, { childList: true });
}
