#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CERT_DIR="${ROOT_DIR}/certs"
NAMESPACE="${NAMESPACE:-admission-webhook}"
SERVICE="${SERVICE:-admission-webhook}"

mkdir -p "${CERT_DIR}"

openssl genrsa -out "${CERT_DIR}/ca.key" 2048
openssl req -x509 -new -nodes -key "${CERT_DIR}/ca.key" \
  -subj "/CN=admission-controller-ca" -days 3650 -out "${CERT_DIR}/ca.crt"

openssl genrsa -out "${CERT_DIR}/tls.key" 2048

cat > "${CERT_DIR}/csr.conf" <<EOF_CONF
[req]
req_extensions = v3_req
distinguished_name = req_distinguished_name
[req_distinguished_name]
[v3_req]
subjectAltName = @alt_names
[alt_names]
DNS.1 = ${SERVICE}
DNS.2 = ${SERVICE}.${NAMESPACE}
DNS.3 = ${SERVICE}.${NAMESPACE}.svc
DNS.4 = ${SERVICE}.${NAMESPACE}.svc.cluster.local
EOF_CONF

openssl req -new -key "${CERT_DIR}/tls.key" \
  -subj "/CN=${SERVICE}.${NAMESPACE}.svc" \
  -out "${CERT_DIR}/server.csr" -config "${CERT_DIR}/csr.conf"

openssl x509 -req -in "${CERT_DIR}/server.csr" \
  -CA "${CERT_DIR}/ca.crt" -CAkey "${CERT_DIR}/ca.key" -CAcreateserial \
  -out "${CERT_DIR}/tls.crt" -days 3650 -extensions v3_req -extfile "${CERT_DIR}/csr.conf"

echo "certs written to ${CERT_DIR}"
