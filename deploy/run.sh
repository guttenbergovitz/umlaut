#!/bin/sh
# Lambda handler: AWS Lambda Web Adapter starts this and forwards requests to the address below.
# Forms and image presets are files; the build packs them when it is given them.
if [ -f ./forms.yaml ]; then export UMLAUT_FORMS_PATH=./forms.yaml; fi
if [ -f ./webhooks.yaml ]; then export UMLAUT_WEBHOOKS_PATH=./webhooks.yaml; fi
if [ -f ./media-presets.yaml ]; then export UMLAUT_MEDIA_PRESETS=./media-presets.yaml; fi
exec ./umlaut serve \
  --schema ./content-types.yaml \
  --addr 127.0.0.1:8080 \
  --dynamodb-prefix "$UMLAUT_DYNAMODB_PREFIX" \
  --snapshot-s3 "$UMLAUT_SNAPSHOT_BUCKET" \
  --skip-startup-sync
