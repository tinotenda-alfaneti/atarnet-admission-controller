# Admission Controller Lab

Goal: security + learning using built-in admission controllers and a Go validating webhook.

What this repo includes:
- Pod Security Admission (PSA) namespace labels
- A ValidatingAdmissionPolicy (CEL) + binding for Pods
- A Go validating webhook (TLS, Deployment, Service, WebhookConfiguration)
- Test manifests that should fail and pass

## Prereqs
- A Kubernetes cluster that supports `ValidatingAdmissionPolicy` (admissionregistration.k8s.io/v1)
- `kubectl` (for MicroK8s: `microk8s kubectl`)

Check support:
```bash
kubectl api-resources | rg -i 'ValidatingAdmissionPolicy|ValidatingAdmissionPolicyBinding'
# If rg isn't installed:
# kubectl api-resources | grep -i 'ValidatingAdmissionPolicy\|ValidatingAdmissionPolicyBinding'
```

## Quickstart (Built-in Policy Only)
1. Create the lab namespace (PSA labels + policy scope):
```bash
kubectl apply -f manifests/namespace-lab.yaml
```

2. Apply the validating policy + binding:
```bash
kubectl apply -f manifests/validating-admission-policy.yaml
```

3. Try a failing Pod (missing `owner` label and `runAsNonRoot`):
```bash
kubectl apply -f manifests/tests/pod-bad.yaml
```

4. Try a passing Pod:
```bash
kubectl apply -f manifests/tests/pod-good.yaml
```

Optional: enforce PSA once you're ready (start with warn/audit only, then enforce):
```bash
kubectl label ns admission-lab pod-security.kubernetes.io/enforce=baseline --overwrite
```

## Makefile Targets
```bash
make build
make load
make deploy
make test
```
Notes:
- `LOAD_CMD` defaults to MicroK8s (`microk8s ctr image import -`). Override as needed:
  `make load LOAD_CMD="kind load docker-image"` or `make load LOAD_CMD="nerdctl --namespace k8s.io image import -"`
- `KUBECTL` defaults to `kubectl`. For MicroK8s: `make deploy KUBECTL="microk8s kubectl"`

## Go Webhook (ValidatingAdmissionWebhook) with cert-manager

Prereq: cert-manager installed in your cluster.

### Configurable Policy Checks
The webhook loads policy settings from `manifests/webhook/configmap.yaml` (mounted at `/config/policy.json`, JSON format).
Edit the ConfigMap to enable/disable checks, then re-apply and restart the webhook.

Supported checks:
- `ownerLabel`: require `owner` label on Pod or pod template labels
- `runAsNonRoot`: require `securityContext.runAsNonRoot=true` (container or pod-level default)
- `readOnlyRootFilesystem`: require `securityContext.readOnlyRootFilesystem=true` on containers
- `noPrivileged`: reject containers with `securityContext.privileged=true`
- `noHostPath`: reject `hostPath` volumes

The webhook validates Pods, Deployments, and StatefulSets by inspecting their pod templates.
Admission responses include warnings and audit annotations for explainability.

### 1) Build and load the image
```bash
make build
make load
```

### 2) Deploy cert-manager resources and webhook
```bash
make deploy
```

### 3) Validate behavior
```bash
make test
```

For the optional checks (`readOnlyRootFilesystem`, `noPrivileged`, `noHostPath`), run:
```bash
make test-extended
```

## Manual TLS (optional fallback)
If you do not want to use cert-manager, use the scripts below and patch the webhook CA bundle:
```bash
scripts/gen-certs.sh
kubectl apply -f manifests/webhook/namespace.yaml
scripts/create-tls-secret.sh
kubectl apply -f manifests/webhook/deployment.yaml
kubectl apply -f manifests/webhook/service.yaml
kubectl apply -f manifests/webhook/webhook-configuration.yaml
scripts/patch-webhook.sh
```

## Cleanup
```bash
kubectl delete -f manifests/validating-admission-policy.yaml
kubectl delete ns admission-lab
```

## Notes
- The policy only applies to namespaces labeled `policy=enforce`.
- The webhook also scopes to namespaces labeled `policy=enforce`.
- If your cluster does not have `ValidatingAdmissionWebhook` enabled, you must enable it on the API server.
