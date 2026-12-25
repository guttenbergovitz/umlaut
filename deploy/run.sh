#!/bin/sh
# Lambda handler: AWS Lambda Web Adapter starts this and forwards requests to the address below.
exec ./umlaut serve \
  --schema ./content-types.yaml \
  --addr 127.0.0.1:8080 \
  --dynamodb-prefix "$UMLAUT_DYNAMODB_PREFIX" \
  --snapshot-s3 "$UMLAUT_SNAPSHOT_BUCKET" \
  --skip-startup-sync
