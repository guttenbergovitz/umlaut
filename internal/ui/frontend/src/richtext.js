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
      media: { default: null },
      alt: { default: '' },
      caption: { default: '' },
    };
  },
  parseHTML() {
    return [{ tag: 'figure[data-media]' }];
  },
  renderHTML({ HTMLAttributes }) {
    const { media, alt, caption } = HTMLAttributes;
    const img = ['img', { src: `/media/${encodeURIComponent(media ?? '')}/large.webp`, alt: alt ?? '' }];
    if (caption) {
      return ['figure', { 'data-media': media ?? '' }, img, ['figcaption', {}, caption]];
    }
    return ['figure', { 'data-media': media ?? '' }, img];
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
    onUpdate({ editor: instance }) {
      input.value = JSON.stringify(clean(instance.getJSON()));
      input.dispatchEvent(new Event('input', { bubbles: true }));
    },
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
