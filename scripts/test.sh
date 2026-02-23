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

expect_fail "$KUBECTL" apply -f manifests/tests/pod-bad.yaml
expect_ok "$KUBECTL" apply -f manifests/tests/pod-good.yaml

expect_fail "$KUBECTL" apply -f manifests/tests/deployment-bad.yaml
expect_ok "$KUBECTL" apply -f manifests/tests/deployment-good.yaml

expect_fail "$KUBECTL" apply -f manifests/tests/statefulset-bad.yaml
expect_ok "$KUBECTL" apply -f manifests/tests/statefulset-good.yaml
