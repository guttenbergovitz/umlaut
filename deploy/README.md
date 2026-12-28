# Deploying to AWS

Two CloudFormation stacks (ADR 0051): the public path and the admin plane. Neither has been run
against a real AWS account yet.

```sh
# 1. Public path: bucket and CloudFront.
aws cloudformation deploy --template-file deploy/public-snapshot.yaml --stack-name umlaut-public
aws cloudformation describe-stacks --stack-name umlaut-public --query 'Stacks[0].Outputs'

# 2. Build the function and upload it.
task build:lambda SCHEMA=path/to/content-types.yaml   # FORMS=forms.yaml PRESETS=presets.yaml
aws cloudformation package --template-file deploy/lambda.yaml \
  --s3-bucket YOUR_ARTEFACT_BUCKET --output-template-file deploy/dist/packaged.yaml

# 3. Admin plane.
aws cloudformation deploy --template-file deploy/dist/packaged.yaml --stack-name umlaut-admin \
  --capabilities CAPABILITY_IAM --parameter-overrides \
  SnapshotBucket=... SnapshotWriterPolicyArn=... AdminUsername=... AdminPassword=...

# 4. Create the content tables, once and again after adding a collection. The function has no right
#    to create tables. Stop the server with Ctrl-C once it is listening.
go run ./cmd/umlaut serve --schema path/to/content-types.yaml \
  --dynamodb-prefix umlaut --dynamodb-ensure-tables
```

Optional settings are stack parameters: `SmtpUrl` and `SmtpFrom` for mail, `PublicBaseUrl` for password reset links
(deploy once, then again with the panel address from the `AdminUrl` output, without `admin/`), `PreviewSecret` and
`PreviewUrl` for previews, `FormsOrigins` for forms posted from another site, `AdminToken` for scripts.

Limits of this setup (state on 2026-12-28 — never deployed to real AWS; Proposed ADRs 0069–0072 address
several of these and are **not** accepted yet):

- **Public media is not in the public bucket.** The snapshot writer writes JSON and Markdown only. Image and
  file URLs `/media/...` are served dynamically by the Lambda function from `MediaBucket` and on-demand
  derivatives, not by the public CloudFront bucket. Serving media from the public static plane is Proposed
  ADR 0069 (bead `umlaut-ic8.2`).
- **No WAF and no OIDC variables wired yet.** The Function URL is public (`AuthType: NONE`) without WAF, and
  `UMLAUT_OIDC_*` variables must be added to the function by hand (Proposed ADR 0072, bead `umlaut-ic8.5`).
- **Schema change gate is SQLite-only.** DynamoDB startup ignores `--accept-schema-change` and stores no
  model baseline (Proposed ADR 0071, bead `umlaut-ic8.4`).
- **Snapshot sync rewrites the whole type under the write lock.** Every publish uploads all published
  records of that type to S3 synchronously inside the global write lock (Proposed ADR 0070, bead
  `umlaut-ic8.3`). Avoid large collections until ADR 0070 is decided.
- The function starts with `--skip-startup-sync`. After a change of the content model, rewrite the
  public copy and rebuild slug claims by running `umlaut schema reconcile` once it exists (ADR 0071), or
  today by running the server once with `--snapshot-s3` against the same tables without
  `--skip-startup-sync` (note that slug claims are only reconciled when sync is not skipped).
- Uploads are limited to 4 MiB, the function URL request limit.
- A new access pattern on an existing collection needs its index added to the table by hand.
- Single sign-on needs the `UMLAUT_OIDC_*` variables added to the function.
- A form with `notify` needs `SmtpUrl` and `SmtpFrom`; without them the function does not start.
- The function must reach the mail server. A password reset mail is sent after the response and may be lost when
  Lambda freezes the instance.
