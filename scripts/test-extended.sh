#!/usr/bin/env bash
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"

expect_fail() {
  if "$@"; then
    echo "expected failure but succeeded: $*" >&2
    exit 1
  fi
  echo "expected failure: $*"
}

expect_ok() {
  if "$@"; then
    echo "ok: $*"
    return 0
  fi
  echo "expected success but failed: $*" >&2
  exit 1
}

echo "enabling all checks via ConfigMap"
"$KUBECTL" apply -f manifests/tests/config-all-checks.yaml
"$KUBECTL" rollout restart deployment/admission-webhook -n admission-webhook
"$KUBECTL" rollout status deployment/admission-webhook -n admission-webhook

expect_fail "$KUBECTL" apply -f manifests/tests/pod-bad-readonly.yaml
expect_ok "$KUBECTL" apply -f manifests/tests/pod-good-readonly.yaml

expect_fail "$KUBECTL" apply -f manifests/tests/pod-bad-privileged.yaml
expect_fail "$KUBECTL" apply -f manifests/tests/pod-bad-hostpath.yaml

echo "restoring default checks"
"$KUBECTL" apply -f manifests/webhook/configmap.yaml
"$KUBECTL" rollout restart deployment/admission-webhook -n admission-webhook
"$KUBECTL" rollout status deployment/admission-webhook -n admission-webhook
