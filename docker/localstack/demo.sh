#!/bin/sh
# Buckets of the demo stack: the public copy and uploaded media.
set -e
awslocal s3 mb s3://umlaut-demo-public
awslocal s3 mb s3://umlaut-demo-media
