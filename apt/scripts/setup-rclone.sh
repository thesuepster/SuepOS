#!/usr/bin/env bash
# One-time: store the R2 upload credentials in rclone's config on the Tachyon.
# Create the token first in the Cloudflare dashboard:
#   R2 → Manage API tokens → Create API token → "Object Read & Write",
#   limited to the suepos-apt bucket.
set -euo pipefail
ARGS=("$@")
. "$(dirname "$0")/_inbox.sh"; suepos_inbox rclone
ACCOUNT_ID="6be27aa54cc6ca30950e956bc6299f84"
read -rp  "R2 Access Key ID: " AKID
read -rsp "R2 Secret Access Key: " SECRET; echo
rclone config create suepos-r2 s3 \
  provider=Cloudflare \
  access_key_id="$AKID" secret_access_key="$SECRET" \
  endpoint="https://$ACCOUNT_ID.r2.cloudflarestorage.com" \
  acl=private no_check_bucket=true >/dev/null
echo "Saved rclone remote 'suepos-r2'. Test: rclone lsd suepos-r2:suepos-apt"
