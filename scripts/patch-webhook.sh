#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CERT_DIR="${ROOT_DIR}/certs"
WEBHOOK_NAME="${WEBHOOK_NAME:-admission-webhook}"

if [ ! -f "${CERT_DIR}/ca.crt" ]; then
  echo "missing ${CERT_DIR}/ca.crt; run scripts/gen-certs.sh first" >&2
  exit 1
fi

CABUNDLE="$(base64 < "${CERT_DIR}/ca.crt" | tr -d '\n')"

kubectl patch validatingwebhookconfiguration "${WEBHOOK_NAME}" \
  --type='json' \
  -p="[{\"op\":\"replace\",\"path\":\"/webhooks/0/clientConfig/caBundle\",\"value\":\"${CABUNDLE}\"}]"
