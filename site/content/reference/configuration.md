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
| `--forms` | `UMLAUT_FORMS_PATH` | forms definition file; without it there are no forms |
| `--snapshot-dir` | none | write the public copy to this folder |
| `--snapshot-s3` | none | write the public copy to this S3 bucket; not with `--snapshot-dir` |
| `--dynamodb-prefix` | none | keep records in DynamoDB tables with this prefix; not with `--db` |
| `--dynamodb-ensure-tables` | off | create missing DynamoDB tables on start |
| `--skip-startup-sync` | off | do not rewrite the public copy and slug claims on start |

## Environment variables

| Variable | Meaning |
| --- | --- |
| `UMLAUT_ADMIN_USERNAME` | login of the first administrator, created once |
| `UMLAUT_ADMIN_PASSWORD` | password of the first administrator |
| `UMLAUT_ADMIN_TOKEN` | bearer token for REST writes; at least 32 characters, or the server refuses to start; without it writes are disabled |
| `UMLAUT_TRUSTED_PROXIES` | proxy addresses whose forwarded client address is trusted |
| `UMLAUT_TOTP_KEY` | base64 key, 32 bytes once decoded, that seals second-factor secrets; without it a second factor cannot be set up |
| `UMLAUT_PREVIEW_SECRET` | key, at least 32 bytes, that signs draft preview tokens; without it previews are off and the admin shows no preview link |
| `UMLAUT_PREVIEW_URL` | address drafts open at, for types without `preview_url`; needs the preview secret |
| `UMLAUT_FORMS_PATH` | forms definition file, as `--forms` |
| `UMLAUT_FORMS_ORIGINS` | sites whose pages may post submissions, comma-separated |
| `UMLAUT_SMTP_URL` | mail server, `smtp://user:password@host:587` or `smtps://`; needed for form notifications and password reset |
| `UMLAUT_SMTP_FROM` | sender address of that mail |
| `UMLAUT_PUBLIC_BASE_URL` | the panel's https address; with a mail server, turns on password reset |
| `UMLAUT_MEDIA_S3_BUCKET` | keep uploaded originals in this S3 bucket instead of a folder |
| `UMLAUT_MEDIA_S3_PREFIX` | key prefix inside that bucket |
| `AWS_*` | read by the AWS SDK; `AWS_ENDPOINT_URL_DYNAMODB` and `AWS_ENDPOINT_URL_S3` point at LocalStack |
| `UMLAUT_CATALOGUE` | `1` serves the component catalogue at `/dev/catalogue`, with `?theme=royal\|dark\|light`; off by default |
| `UMLAUT_MEDIA_PATH` | folder for originals and derivative cache; default `media` |
| `UMLAUT_MEDIA_MAX_BYTES` | upload limit in bytes; default 20 MiB |
| `UMLAUT_MEDIA_PRESETS` | YAML file replacing the built-in presets |
| `UMLAUT_OIDC_ISSUER_URL` | OpenID Connect provider; with the three variables below, turns on single sign-on. Must be https (localhost may use http) |
| `UMLAUT_OIDC_CLIENT_ID` | client ID registered with the provider |
| `UMLAUT_OIDC_CLIENT_SECRET` | client secret registered with the provider |
| `UMLAUT_OIDC_REDIRECT_URL` | `https://<host>/admin/sso/callback`, as registered with the provider |
| `UMLAUT_OIDC_AUTO_PROVISION` | `true` creates an account for an unknown verified address; default `false` |
| `UMLAUT_OIDC_DEFAULT_ROLE` | role of a provisioned account; required with auto-provisioning and never `admin` |

Passwords and tokens belong in the environment or a secret store, not in the command line history.

## `umlaut admin reset-password`

Reads the new password from standard input. See [accounts and roles](../../user-guide/accounts/).

## `umlaut admin set-email`

Sets an account's address: `umlaut admin set-email --db <file> --login <login> --email <address>`.

## `umlaut --version`

Prints the release version.
