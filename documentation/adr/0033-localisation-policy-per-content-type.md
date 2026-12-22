# 0033 Localisation policy per content type

- Status: Accepted
- Date: 2026-12-22

## Context

ADR 0032 covers per-field translation. Some content is better translated as a whole: a landing page
whose layout differs by language. Other content should share every value. One setting for all types
fits neither.

## Options considered

1. Localisation on every field only. Cannot express a whole edition per language.
2. Localisation for the whole instance. Too coarse; a settings record and a long article need different
   behaviour.
3. A policy per content type, with three modes and separate fallback rules for editors and readers.

## Decision

Option 3. A type declares its policy when it is defined. A type without a policy is `shared`.

| Mode | Editorial values |
| --- | --- |
| `shared` | one value per field for all locales (default) |
| `fields` | fields marked `localized` have translations (ADR 0032); the rest are shared |
| `document` | each locale has a complete edition of the document under the same record ID, with its own validation and publication state |

System identity stays stable in every mode. In `document` mode, an edition may add, remove or reorder its
own blocks. Reading selects one complete edition. A referenced component uses the policy of its own type.

Fallback is set on the type. `fallback` (editorial) is `none`, `default` or `chain`, and `chain` is the
default. `public_fallback` (delivery) is `none` by default, so a reader who asks for a missing translation
gets no value rather than another language's text unless the type opts in.

```yaml
locales:
  default: en
  supported: [en, pl, de, pt, pt-BR]
  fallbacks:
    pt-BR: [pt, en]
collections:
  pages:
    localisation:
      mode: document
      fallback: chain
      public_fallback: none
```

## Consequences

- Teams choose the cost of translation per type: none, per field, or whole editions.
- `document` mode needs its own publication state per locale; the editorial workflow (ADR 0029 and
  later) must show it.
- The public default of `none` avoids serving text in the wrong language by accident.
