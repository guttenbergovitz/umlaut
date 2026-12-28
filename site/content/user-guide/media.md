---
title: "Media"
description: "Upload images and files, frame them with a focal point and crop, and serve them at stable URLs."
weight: 40
aliases:
  - "/guide/media/"
---

One library for the files your sites use. Each file keeps a stable URL, and a focal point and crop keep images framed on every screen size. Originals and the sizes made from them are kept apart, so a re-crop never touches the original.

**Use this when** images and PDFs are shared across pages or sites.
**Not here** you need a digital asset manager with tagging and rights management.

umlaut keeps uploaded files in a media library. A file is a record of the built-in `media` type, with a title and alt text.

## Uploading

Open **Media** in the panel and use **Upload**. The upload limit is 20 MiB by default. Set `UMLAUT_MEDIA_MAX_BYTES` to change it.

An upload is a draft. Its file and presets are not public until you publish the item.

You can also upload from a record: choose **Upload** beside an image or file field, then pick a file or
upload a new one without leaving the form. When the record shows draft files, the publish control offers to
publish them with it.

In rich text, choose **Image** on the toolbar, pick or upload a picture, and enter its alternative text and,
if you want one, a caption.

Deleting a media item removes its original file and its cached presets too.

An image is refused when its header declares more than 25 million pixels, or no size. The check reads only the header, so a large image is never decoded in full. A crop of an image is refused by the same limit.

Accepted types: JPEG, PNG, GIF, WebP, AVIF, SVG and PDF.

## Framing images

Each image has a **focal point** (a point in the image that stays visible when it is cropped) and an optional **crop box**. Both are stored as fractions of the image's size, so they work at any size. The crop is non-destructive: the original is kept, and the crop applies when a derivative is made (see [ADR 0028](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0028-non-destructive-crop-box.md)).

A change to the focal point or the crop reaches the public image when the image is published again.

## Where files are served

| URL (on the running umlaut server) | What it is |
| --- | --- |
| `/media/{id}/original.{ext}` | the uploaded file, as stored (`Cache-Control: public, max-age=3600`) |
| `/media/{id}/{preset}.{ext}` | a derivative made from a preset (`Cache-Control: public, max-age=3600`) |

**Today these URLs are served by umlaut itself** (even on the AWS Lambda deployment), from local disk or S3 originals with derivatives cached locally. They answer anonymously for **published** media records only; unpublished media answers `404`. Editors see draft previews through authenticated panel routes.

This matters when hosting your public HTML statically: point public image URLs at umlaut's `/media/...` URLs (cached 1 hour, but hitting the CMS) **or** copy media files into your static hosting during your site build, using metadata in `media/<id>.json` / the API (`mime`, `width`, `height`, `alt`, `filename`). Publishing media directly onto public S3/CloudFront is proposed in ADR 0069 — see [Build a site with umlaut](../../developer-guide/building-a-site/) for exact JSON shapes and URL-building helpers.

## Presets

Derivatives are made from named presets. Three are built in:

| Preset | Size | Fit |
| --- | --- | --- |
| `card` | 800 × 600 | cover |
| `large` | 1600 wide | scale down |
| `thumb` | 320 × 320 | cover |

`UMLAUT_MEDIA_PRESETS` points at a YAML file that replaces them. Preset names are lowercase, and `fit` is one of `cover`, `contain`, `fill` or `scale-down`. A preset that is not in the file is a 404. Derivative formats are `webp`, `jpg`, `jpeg` and `png`.

Derivatives are cached on disk under `UMLAUT_MEDIA_PATH`. Deleting a record removes its derivatives (see [ADR 0027](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0027-media-derivative-urls-and-presets.md)).

Image delivery is built on [gorklet](https://github.com/guttenbergovitz/gorklet), a Go image library (see [ADR 0026](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0026-image-delivery-with-gorklet.md)).
