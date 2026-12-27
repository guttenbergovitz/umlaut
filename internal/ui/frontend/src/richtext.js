import { Plugin } from '@tiptap/pm/state';
import { Editor, Extension, Node as TiptapNode } from '@tiptap/core';
import Link from '@tiptap/extension-link';
import { Table, TableCell, TableHeader, TableRow } from '@tiptap/extension-table';
import StarterKit from '@tiptap/starter-kit';

// Allowed attributes mirroring internal/richtext (ADR 0030, ADR 0031).
const ALLOWED = {
  heading: ['level'],
  orderedList: ['start'],
  image: ['media', 'alt', 'caption'],
  table: ['caption'],
  embed: ['provider', 'id', 'hash', 'title', 'thumbnail'],
};

const MAX_HREF_BYTES = 2048;

function clean(node) {
  const out = { type: node.type };
  const keep = ALLOWED[node.type];
  if (keep && node.attrs) {
    const attrs = Object.fromEntries(
      keep
        .filter((key) => node.attrs[key] != null && node.attrs[key] !== '')
        .map((key) => [key, node.attrs[key]]),
    );
    if (Object.keys(attrs).length && (node.type !== 'orderedList' || (attrs.start ?? 1) !== 1)) {
      out.attrs = attrs;
    }
  }
  if (node.text !== undefined) out.text = node.text;
  if (node.marks?.length) {
    out.marks = node.marks.map((mark) =>
      mark.type === 'link'
        ? { type: 'link', attrs: { href: mark.attrs.href } }
        : { type: mark.type },
    );
  }
  if (node.content) out.content = node.content.map(clean);
  return out;
}

// Mirrors richtext.ValidHref in Go.
function validHref(href) {
  if (!href || new TextEncoder().encode(href).length > MAX_HREF_BYTES) return false;
  if (/[\s\p{White_Space}\p{Cc}\\]/u.test(href) || /%(?![\da-f]{2})/i.test(href)) return false;
  if (href.startsWith('#') || (href.startsWith('/') && !href.startsWith('//'))) return true;
  if (!/^https?:\/\/[^/?#]/i.test(href)) return false;
  try {
    const url = new URL(href);
    return (url.protocol === 'http:' || url.protocol === 'https:') && url.hostname !== '';
  } catch {
    return false;
  }
}

const UmlautLink = Link.extend({
  addAttributes() {
    return { href: { default: null } };
  },
});

// A video or map by provider and ID (ADR 0031). The editor shows a card, never the provider's player.
const UmlautEmbed = TiptapNode.create({
  name: 'embed',
  group: 'block',
  atom: true,
  draggable: true,
  addAttributes() {
    const from = (name) => ({ default: '', parseHTML: (el) => el.getAttribute(`data-${name}`) ?? '' });
    return {
      provider: { default: '', parseHTML: (el) => el.getAttribute('data-embed') },
      id: from('id'),
      hash: from('hash'),
      title: from('title'),
      thumbnail: from('thumbnail'),
    };
  },
  parseHTML() {
    return [{ tag: 'figure[data-embed]' }];
  },
  renderHTML({ node }) {
    const { provider, id, hash, title, thumbnail } = node.attrs;
    const data = {
      class: 'rich-embed', 'data-embed': provider, 'data-id': id,
      'data-hash': hash, 'data-title': title, 'data-thumbnail': thumbnail,
    };
    const name = { youtube: 'YouTube', vimeo: 'Vimeo', googlemaps: 'Google Maps', openstreetmap: 'OpenStreetMap' }[provider] ?? provider;
    const caption = ['figcaption', {}, `${title || id} · ${name}`];
    return thumbnail ? ['figure', data, ['img', { src: thumbnail, alt: '' }], caption] : ['figure', data, caption];
  },
});

// A focused chain ready to insert a block. A card just inserted stays selected, and inserting would
// replace it, so the cursor first moves to a new line after it.
function pastBlock(editor) {
  const { node, to } = editor.state.selection;
  const chain = editor.chain().focus();
  return node ? chain.insertContentAt(to, { type: 'paragraph' }).setTextSelection(to + 1) : chain;
}

// Asks for a link and lets the server read it: only it talks to the provider.
async function insertVideo(editor) {
  const link = window.prompt('YouTube or Vimeo video, Google Maps or OpenStreetMap link:', '');
  if (!link) return;
  let reply = null;
  let ok = false;
  try {
    const response = await fetch(`/admin/video-lookup?url=${encodeURIComponent(link)}`, { headers: { Accept: 'application/json' } });
    ok = response.ok;
    reply = await response.json();
  } catch {}
  const value = ok ? reply : reply?.value;
  if (!ok) window.alert(reply?.error ?? 'The link could not be looked up.');
  if (value) pastBlock(editor).insertContent({ type: 'embed', attrs: value }).run();
}

// A table may carry a caption; it is edited in the table bar.
const UmlautTable = Table.extend({
  addAttributes() {
    return { caption: { default: '', parseHTML: (el) => el.querySelector('caption')?.textContent ?? '' } };
  },
});

// Cells hold paragraphs only and are never merged (ADR 0031), also when pasted from elsewhere.
const plainCell = (cell) => cell.extend({
  content: 'paragraph+',
  addAttributes() {
    return {
      colspan: { default: 1, parseHTML: () => 1 },
      rowspan: { default: 1, parseHTML: () => 1 },
      colwidth: { default: null, parseHTML: () => null },
    };
  },
});

// A pasted cell with a heading or a list would break the table apart, so its content becomes paragraphs.
function flattenCells(html) {
  if (!/<t[dh][\s>]/i.test(html)) return html;
  const doc = new DOMParser().parseFromString(html, 'text/html');
  const blocks = 'h1,h2,h3,h4,h5,h6,blockquote,ul,ol,li,div,pre';
  // Innermost first, so a wrapper is judged after its content.
  for (const el of [...doc.querySelectorAll(`:is(td,th) :is(${blocks})`)].reverse()) {
    if (el.querySelector('p') || el.matches('ul,ol')) {
      el.replaceWith(...el.childNodes);
      continue;
    }
    const paragraph = doc.createElement('p');
    paragraph.append(...el.childNodes);
    el.replaceWith(paragraph);
  }
  return doc.body.innerHTML;
}

const TABLE_ACTIONS = {
  rowAdd: 'addRowAfter',
  columnAdd: 'addColumnAfter',
  rowDelete: 'deleteRow',
  columnDelete: 'deleteColumn',
  headerRow: 'toggleHeaderRow',
  headerColumn: 'toggleHeaderColumn',
  tableDelete: 'deleteTable',
};

// Block image referencing a media record ID (ADR 0031), never an arbitrary URL.
const UmlautImage = TiptapNode.create({
  name: 'image',
  group: 'block',
  atom: true,
  draggable: true,
  addAttributes() {
    return {
      media: { default: null, parseHTML: (el) => el.getAttribute('data-media') },
      alt: { default: '', parseHTML: (el) => el.querySelector('img')?.getAttribute('alt') ?? '' },
      caption: { default: '', parseHTML: (el) => el.querySelector('figcaption')?.textContent ?? '' },
    };
  },
  parseHTML() {
    return [{ tag: 'figure[data-media]' }];
  },
  // The editor shows the original through the admin route, which serves drafts too.
  renderHTML({ node }) {
    const { media, alt, caption } = node.attrs;
    const img = ['img', { src: `/admin/media/${encodeURIComponent(media ?? '')}/original`, alt: alt ?? '' }];
    if (caption) {
      return ['figure', { 'data-media': media ?? '' }, img, ['figcaption', {}, caption]];
    }
    return ['figure', { 'data-media': media ?? '' }, img];
  },
});

// Picks or uploads a picture in the media drawer of the admin script, then asks for its texts.
function insertImage(editor) {
  document.dispatchEvent(new CustomEvent('umlaut:open-media-drawer', {
    detail: {
      type: 'media:image',
      onSelect: (option) => {
        const alt = window.prompt('Alternative text (what the image shows; empty if decorative):', '');
        if (alt === null) return;
        const caption = window.prompt('Caption (optional):', '') ?? '';
        pastBlock(editor).insertContent({ type: 'image', attrs: { media: option.id, alt, caption } }).run();
      },
    },
  }));
}

// A table field is a document that holds one table, or nothing.
const TableDocument = TiptapNode.create({ name: 'doc', topNode: true, content: 'table?' });

// Its header cells are where the model puts them, whatever rows and columns were added or removed.
const fixedHeaders = (header) => Extension.create({
  name: 'fixedHeaders',
  addProseMirrorPlugins() {
    return [new Plugin({
      appendTransaction(transactions, _old, state) {
        if (!transactions.some((tr) => tr.docChanged)) return null;
        const tr = state.tr;
        state.doc.forEach((table, tableAt) => table.forEach((row, rowAt, r) => row.forEach((cell, cellAt, c) => {
          const heads = (r === 0 && (header === 'row' || header === 'both'))
            || (c === 0 && (header === 'column' || header === 'both'));
          const want = heads ? 'tableHeader' : 'tableCell';
          if (cell.type.name !== want) tr.setNodeMarkup(tableAt + rowAt + cellAt + 2, state.schema.nodes[want], cell.attrs);
        })));
        return tr.docChanged ? tr : null;
      },
    })];
  },
});

function parseDoc(raw) {
  if (!raw || !raw.trim()) return { type: 'doc', content: [{ type: 'paragraph' }] };
  try {
    const parsed = JSON.parse(raw);
    return parsed?.type === 'doc' ? parsed : { type: 'doc', content: [{ type: 'paragraph' }] };
  } catch {
    return { type: 'doc', content: [{ type: 'paragraph' }] };
  }
}

function mountEditor(host) {
  const input = host.querySelector('input[type="hidden"], textarea');
  const surface = host.querySelector('[data-richtext-surface]');
  if (!input || !surface) return null;

  const tableOnly = 'tableOnly' in host.dataset;
  const links = !tableOnly || host.dataset.tableLinks === 'true';
  const start = parseDoc(input.value);
  if (tableOnly && !input.value.trim()) start.content = [];

  const editor = new Editor({
    element: surface,
    extensions: [
      StarterKit.configure({
        heading: { levels: [2, 3, 4] },
        codeBlock: false,
        code: false,
        horizontalRule: false,
        strike: false,
        underline: false,
        link: false,
        ...(tableOnly ? { document: false, trailingNode: false } : {}),
      }),
      ...(links ? [UmlautLink.configure({ openOnClick: false, isAllowedUri: (url) => validHref(url) })] : []),
      ...(tableOnly ? [TableDocument, fixedHeaders(host.dataset.tableHeader)] : [UmlautImage, UmlautEmbed]),
      UmlautTable.configure({ resizable: false }),
      TableRow,
      plainCell(TableCell),
      plainCell(TableHeader),
    ],
    content: start,
    // The classes are those of the vendored stylesheet (ADR 0018).
    editorProps: {
      attributes: { class: 'rich-content', 'aria-label': host.dataset.label ?? 'Rich text' },
      transformPastedHTML: flattenCells,
    },
    onUpdate({ editor: instance }) {
      const doc = instance.getJSON();
      // A table field without its table is empty, so that "required" applies.
      input.value = tableOnly && !doc.content?.length ? '' : JSON.stringify(clean(doc));
      input.dispatchEvent(new Event('input', { bubbles: true }));
    },
  });

  // The stylesheet hides the toolbar until the editor is ready, and marks the pressed buttons.
  host.dataset.ready = '';
  const levels = { h2: 2, h3: 3, h4: 4 };
  const tableBar = host.querySelector('[data-rt-table]');
  const caption = host.querySelector('[data-rt-caption]');
  caption?.addEventListener('input', () => editor.commands.updateAttributes('table', { caption: caption.value }));
  // Enter in the caption goes back to the text rather than submitting the record.
  caption?.addEventListener('keydown', (event) => {
    if (event.key !== 'Enter') return;
    event.preventDefault();
    editor.commands.focus();
  });
  const refresh = () => {
    if (tableBar) {
      // A table field has nothing but its table, so its bar and caption show whenever there is one.
      tableBar.hidden = tableOnly ? !editor.state.doc.childCount : !editor.isActive('table');
      if (caption && document.activeElement !== caption) caption.value = editor.getAttributes('table').caption ?? '';
    }
    for (const button of host.querySelectorAll('[data-rt-action]')) {
      const action = button.dataset.rtAction;
      if (action === 'image' || action === 'video' || action === 'table' || action in TABLE_ACTIONS) continue;
      const active = levels[action] ? editor.isActive('heading', { level: levels[action] }) : editor.isActive(action);
      button.setAttribute('aria-pressed', String(active));
    }
  };
  editor.on('transaction', refresh);
  refresh();

  host.addEventListener('click', (event) => {
    const button = event.target.closest('[data-rt-action]');
    if (!button) return;
    event.preventDefault();
    const action = button.dataset.rtAction;
    const chain = editor.chain().focus();
    if (action in TABLE_ACTIONS) {
      chain[TABLE_ACTIONS[action]]().run();
      return;
    }
    switch (action) {
      case 'bold': chain.toggleBold().run(); break;
      case 'italic': chain.toggleItalic().run(); break;
      case 'h2': chain.toggleHeading({ level: 2 }).run(); break;
      case 'h3': chain.toggleHeading({ level: 3 }).run(); break;
      case 'h4': chain.toggleHeading({ level: 4 }).run(); break;
      case 'bulletList': chain.toggleBulletList().run(); break;
      case 'orderedList': chain.toggleOrderedList().run(); break;
      case 'blockquote': chain.toggleBlockquote().run(); break;
      case 'image': insertImage(editor); break;
      case 'video': insertVideo(editor); break;
      case 'table':
        // One table at a time: tables do not nest.
        if (!editor.isActive('table')) pastBlock(editor).insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run();
        break;
      case 'link': {
        const href = window.prompt('Link URL (https://, /path, or #anchor):', editor.getAttributes('link').href ?? '');
        if (href === null) return;
        if (href === '') {
          chain.unsetLink().run();
          return;
        }
        if (validHref(href)) {
          chain.setLink({ href }).run();
        }
        break;
      }
      default:
        break;
    }
  });

  return editor;
}

export function initRichTextEditors(root = document) {
  const editors = [];
  for (const host of root.querySelectorAll('[data-richtext-editor]')) {
    const ed = mountEditor(host);
    if (ed) editors.push(ed);
  }
  return editors;
}

if (typeof document !== 'undefined') {
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', () => initRichTextEditors());
  } else {
    initRichTextEditors();
  }
}
