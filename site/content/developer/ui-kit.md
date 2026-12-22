---
title: "UI kit"
description: "How the admin panel's components and assets are built and synchronised."
weight: 30
---

The admin panel is rendered on the server with [templ](https://templ.guide). Its components are in `internal/ui`, and each one is a templ function with typed properties.

The stylesheets and the admin script are copies of the reference admin assets. The copy is made by a task, which needs two environment variables:

- `UMLAUT_UI_REFERENCE`: the folder with the reference assets;
- `UMLAUT_UI_FROM`: the product name in those assets, which the task replaces with `umlaut`.

```sh
task ui:assets
```

Generated `*_templ.go` files are committed. After editing a `.templ` file, run `templ generate` for the package, with `-f` if the generator reports nothing to do.

The reference markup and assets are the contract for the panel's look and behaviour ([ADR 0018](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0018-ui-kit-matches-reference-markup.md)). A drift test fails when the copies differ from the reference.
