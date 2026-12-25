import { Editor, Node as TiptapNode } from '@tiptap/core';
import Link from '@tiptap/extension-link';
import StarterKit from '@tiptap/starter-kit';

// Allowed attributes mirroring internal/richtext (ADR 0030, ADR 0031).
const ALLOWED = {
  heading: ['level'],
  orderedList: ['start'],
  image: ['media', 'alt', 'caption'],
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
        editor.chain().focus().insertContent({ type: 'image', attrs: { media: option.id, alt, caption } }).run();
      },
    },
  }));
}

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
      }),
      UmlautLink.configure({
        openOnClick: false,
        isAllowedUri: (url) => validHref(url),
      }),
      UmlautImage,
    ],
    content: parseDoc(input.value),
    // The classes are those of the vendored stylesheet (ADR 0018).
    editorProps: { attributes: { class: 'rich-content', 'aria-label': host.dataset.label ?? 'Rich text' } },
    onUpdate({ editor: instance }) {
      input.value = JSON.stringify(clean(instance.getJSON()));
      input.dispatchEvent(new Event('input', { bubbles: true }));
    },
  });

  // The stylesheet hides the toolbar until the editor is ready, and marks the pressed buttons.
  host.dataset.ready = '';
  const levels = { h2: 2, h3: 3, h4: 4 };
  editor.on('transaction', () => {
    for (const button of host.querySelectorAll('[data-rt-action]')) {
      const action = button.dataset.rtAction;
      if (action === 'image') continue;
      const active = levels[action] ? editor.isActive('heading', { level: levels[action] }) : editor.isActive(action);
      button.setAttribute('aria-pressed', String(active));
    }
  });

  host.addEventListener('click', (event) => {
    const button = event.target.closest('[data-rt-action]');
    if (!button) return;
    event.preventDefault();
    const action = button.dataset.rtAction;
    const chain = editor.chain().focus();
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
