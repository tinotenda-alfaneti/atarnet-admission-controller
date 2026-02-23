Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$kubectl = if ($env:KUBECTL) { $env:KUBECTL } else { "kubectl" }

function Invoke-ExpectFail {
    param(
        [Parameter(Mandatory = $true)]
        [string[]]$Command
    )
    & $Command
    if ($LASTEXITCODE -eq 0) {
        Write-Error ("expected failure but succeeded: " + ($Command -join " "))
        exit 1
    }
    Write-Host ("expected failure: " + ($Command -join " "))
}

function Invoke-ExpectOk {
    param(
        [Parameter(Mandatory = $true)]
        [string[]]$Command
    )
    & $Command
    if ($LASTEXITCODE -ne 0) {
        Write-Error ("expected success but failed: " + ($Command -join " "))
        exit 1
    }
    Write-Host ("ok: " + ($Command -join " "))
}

Invoke-ExpectFail @($kubectl, "apply", "-f", "manifests/tests/pod-bad.yaml")
Invoke-ExpectOk @($kubectl, "apply", "-f", "manifests/tests/pod-good.yaml")

Invoke-ExpectFail @($kubectl, "apply", "-f", "manifests/tests/deployment-bad.yaml")
Invoke-ExpectOk @($kubectl, "apply", "-f", "manifests/tests/deployment-good.yaml")

Invoke-ExpectFail @($kubectl, "apply", "-f", "manifests/tests/statefulset-bad.yaml")
Invoke-ExpectOk @($kubectl, "apply", "-f", "manifests/tests/statefulset-good.yaml")

Write-Host "enabling all checks via ConfigMap"
& $kubectl apply -f "manifests/tests/config-all-checks.yaml"
if ($LASTEXITCODE -ne 0) { exit 1 }
& $kubectl rollout restart deployment/admission-webhook -n admission-webhook
if ($LASTEXITCODE -ne 0) { exit 1 }
& $kubectl rollout status deployment/admission-webhook -n admission-webhook
if ($LASTEXITCODE -ne 0) { exit 1 }

Invoke-ExpectFail @($kubectl, "apply", "-f", "manifests/tests/pod-bad-readonly.yaml")
Invoke-ExpectOk @($kubectl, "apply", "-f", "manifests/tests/pod-good-readonly.yaml")
Invoke-ExpectFail @($kubectl, "apply", "-f", "manifests/tests/pod-bad-privileged.yaml")
Invoke-ExpectFail @($kubectl, "apply", "-f", "manifests/tests/pod-bad-hostpath.yaml")

Write-Host "restoring default checks"
& $kubectl apply -f "manifests/webhook/configmap.yaml"
if ($LASTEXITCODE -ne 0) { exit 1 }
& $kubectl rollout restart deployment/admission-webhook -n admission-webhook
if ($LASTEXITCODE -ne 0) { exit 1 }
& $kubectl rollout status deployment/admission-webhook -n admission-webhook
if ($LASTEXITCODE -ne 0) { exit 1 }
