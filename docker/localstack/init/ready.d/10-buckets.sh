#!/bin/sh
# Runs once LocalStack is ready. Creates the buckets the publish spike and media use in development.
set -e
for bucket in umlaut-dev-media umlaut-dev-snapshots; do
  awslocal s3 mb "s3://${bucket}" 2>/dev/null || true
done
echo "umlaut: development buckets ready"
