---
title: "Configuration"
description: "Every flag and environment variable of umlaut serve."
weight: 10
---

## `umlaut serve`

| Flag | Default | Meaning |
| --- | --- | --- |
| `--schema` | required | the content model file |
| `--addr` | set in the command | address to listen on, e.g. `127.0.0.1:3000` |
| `--db` | none | SQLite file; without it records are in memory |
| `--accept-schema-change` | off | start even when the model has breaking changes |

## Environment variables

| Variable | Meaning |
| --- | --- |
| `UMLAUT_ADMIN_USERNAME` | login of the first administrator, created once |
| `UMLAUT_ADMIN_PASSWORD` | password of the first administrator |
| `UMLAUT_ADMIN_TOKEN` | bearer token for REST writes; at least 32 characters, or the server refuses to start; without it writes are disabled |
| `UMLAUT_TRUSTED_PROXIES` | proxy addresses whose forwarded client address is trusted |
| `UMLAUT_TOTP_KEY` | base64 key, 32 bytes once decoded, that seals second-factor secrets; without it a second factor cannot be set up |
| `UMLAUT_CATALOGUE` | `1` serves the component catalogue at `/dev/catalogue`, with `?theme=royal\|dark\|light`; off by default |
| `UMLAUT_MEDIA_PATH` | folder for originals and derivative cache; default `media` |
| `UMLAUT_MEDIA_MAX_BYTES` | upload limit in bytes; default 20 MiB |
| `UMLAUT_MEDIA_PRESETS` | YAML file replacing the built-in presets |

Passwords and tokens belong in the environment or a secret store, not in the command line history.

## `umlaut admin reset-password`

Reads the new password from standard input. See [accounts and roles](../../user-guide/accounts/).

## `umlaut --version`

Prints the release version.
