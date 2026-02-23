package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type policyChecks struct {
	OwnerLabel             *bool `json:"ownerLabel"`
	RunAsNonRoot           *bool `json:"runAsNonRoot"`
	ReadOnlyRootFilesystem *bool `json:"readOnlyRootFilesystem"`
	NoPrivileged           *bool `json:"noPrivileged"`
	NoHostPath             *bool `json:"noHostPath"`
}

type policyConfig struct {
	Checks policyChecks `json:"checks"`
}

type policyRules struct {
	OwnerLabel             bool
	RunAsNonRoot           bool
	ReadOnlyRootFilesystem bool
	NoPrivileged           bool
	NoHostPath             bool
}

type admissionTarget struct {
	Kind      string
	Namespace string
	Name      string
	Labels    map[string]string
	Spec      *corev1.PodSpec
}

type evaluationResult struct {
	Allowed          bool
	DenyMessage      string
	DenyCheck        string
	Warnings         []string
	AuditAnnotations map[string]string
}

const (
	checkOwnerLabel             = "ownerLabel"
	checkRunAsNonRoot           = "runAsNonRoot"
	checkReadOnlyRootFilesystem = "readOnlyRootFilesystem"
	checkNoPrivileged           = "noPrivileged"
	checkNoHostPath             = "noHostPath"
)

func main() {
	addr := flag.String("addr", ":8443", "listen address")
	certFile := flag.String("tls-cert-file", "/tls/tls.crt", "TLS cert file")
	keyFile := flag.String("tls-private-key-file", "/tls/tls.key", "TLS key file")
	policyPath := flag.String("policy-config", "/config/policy.json", "policy config file (JSON)")
	flag.Parse()

	rules := loadPolicyRules(*policyPath)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/validate-pods", func(w http.ResponseWriter, r *http.Request) {
		validateAdmission(w, r, rules)
	})

	server := &http.Server{
		Addr:    *addr,
		Handler: mux,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}

	log.Printf("starting webhook server on %s", *addr)
	if err := server.ListenAndServeTLS(*certFile, *keyFile); err != nil {
		log.Printf("server stopped: %v", err)
		os.Exit(1)
	}
}

func validateAdmission(w http.ResponseWriter, r *http.Request, rules policyRules) {
	if r.Body == nil {
		http.Error(w, "empty body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}

	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		http.Error(w, "invalid content-type, expected application/json", http.StatusUnsupportedMediaType)
		return
	}

	var review admissionv1.AdmissionReview
	if err := json.Unmarshal(body, &review); err != nil {
		http.Error(w, "failed to parse AdmissionReview", http.StatusBadRequest)
		return
	}

	response := &admissionv1.AdmissionResponse{}
	if review.Request == nil {
		response.Allowed = false
		response.Result = &metav1.Status{Message: "empty request"}
		writeResponse(w, review, response)
		return
	}

	response.UID = review.Request.UID

	target, supported, err := extractTarget(review.Request)
	if err != nil {
		response.Allowed = false
		response.Result = &metav1.Status{Message: err.Error()}
		writeResponse(w, review, response)
		return
	}
	if !supported {
		response.Allowed = true
		writeResponse(w, review, response)
		return
	}

	result := evaluateTarget(target, rules)
	response.Allowed = result.Allowed
	response.Warnings = result.Warnings
	response.AuditAnnotations = result.AuditAnnotations
	if !result.Allowed {
		response.Result = &metav1.Status{Message: result.DenyMessage}
	}

	log.Printf("validated %s %s/%s allowed=%v", target.Kind, target.Namespace, target.Name, result.Allowed)
	writeResponse(w, review, response)
}

func loadPolicyRules(path string) policyRules {
	defaults := defaultPolicyRules()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			log.Printf("policy config not found at %s, using defaults", path)
			return defaults
		}
		log.Printf("failed to read policy config at %s: %v (using defaults)", path, err)
		return defaults
	}
	if len(bytes.TrimSpace(data)) == 0 {
		log.Printf("policy config at %s is empty, using defaults", path)
		return defaults
	}

	var cfg policyConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		log.Printf("failed to parse policy config at %s: %v (using defaults)", path, err)
		return defaults
	}

	rules := resolvePolicyRules(cfg, defaults)
	log.Printf(
		"loaded policy config: ownerLabel=%v runAsNonRoot=%v readOnlyRootFilesystem=%v noPrivileged=%v noHostPath=%v",
		rules.OwnerLabel,
		rules.RunAsNonRoot,
		rules.ReadOnlyRootFilesystem,
		rules.NoPrivileged,
		rules.NoHostPath,
	)
	return rules
}

func defaultPolicyRules() policyRules {
	return policyRules{
		OwnerLabel:             true,
		RunAsNonRoot:           true,
		ReadOnlyRootFilesystem: false,
		NoPrivileged:           false,
		NoHostPath:             false,
	}
}

func resolvePolicyRules(cfg policyConfig, defaults policyRules) policyRules {
	rules := defaults

	if cfg.Checks.OwnerLabel != nil {
		rules.OwnerLabel = *cfg.Checks.OwnerLabel
	}
	if cfg.Checks.RunAsNonRoot != nil {
		rules.RunAsNonRoot = *cfg.Checks.RunAsNonRoot
	}
	if cfg.Checks.ReadOnlyRootFilesystem != nil {
		rules.ReadOnlyRootFilesystem = *cfg.Checks.ReadOnlyRootFilesystem
	}
	if cfg.Checks.NoPrivileged != nil {
		rules.NoPrivileged = *cfg.Checks.NoPrivileged
	}
	if cfg.Checks.NoHostPath != nil {
		rules.NoHostPath = *cfg.Checks.NoHostPath
	}

	return rules
}

func extractTarget(req *admissionv1.AdmissionRequest) (admissionTarget, bool, error) {
	switch req.Kind.Kind {
	case "Pod":
		var pod corev1.Pod
		if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
			return admissionTarget{}, true, fmt.Errorf("could not decode pod")
		}
		return admissionTarget{
			Kind:      "Pod",
			Namespace: pod.Namespace,
			Name:      pod.Name,
			Labels:    pod.Labels,
			Spec:      &pod.Spec,
		}, true, nil
	case "Deployment":
		var deploy appsv1.Deployment
		if err := json.Unmarshal(req.Object.Raw, &deploy); err != nil {
			return admissionTarget{}, true, fmt.Errorf("could not decode deployment")
		}
		return admissionTarget{
			Kind:      "Deployment",
			Namespace: deploy.Namespace,
			Name:      deploy.Name,
			Labels:    deploy.Spec.Template.Labels,
			Spec:      &deploy.Spec.Template.Spec,
		}, true, nil
	case "StatefulSet":
		var stateful appsv1.StatefulSet
		if err := json.Unmarshal(req.Object.Raw, &stateful); err != nil {
			return admissionTarget{}, true, fmt.Errorf("could not decode statefulset")
		}
		return admissionTarget{
			Kind:      "StatefulSet",
			Namespace: stateful.Namespace,
			Name:      stateful.Name,
			Labels:    stateful.Spec.Template.Labels,
			Spec:      &stateful.Spec.Template.Spec,
		}, true, nil
	default:
		return admissionTarget{}, false, nil
	}
}

func evaluateTarget(target admissionTarget, rules policyRules) evaluationResult {
	enabled := enabledChecks(rules)
	disabled := disabledChecks(rules)

	if rules.OwnerLabel {
		if target.Labels == nil {
			return denyResult(target, enabled, disabled, checkOwnerLabel, "pods must have label: owner")
		}
		owner := strings.TrimSpace(target.Labels["owner"])
		if owner == "" {
			return denyResult(target, enabled, disabled, checkOwnerLabel, "pods must have label: owner")
		}
	}

	if rules.RunAsNonRoot {
		if !allContainersRunAsNonRoot(target.Spec) {
			return denyResult(target, enabled, disabled, checkRunAsNonRoot, "containers must set securityContext.runAsNonRoot=true")
		}
	}

	if rules.ReadOnlyRootFilesystem {
		if !allContainersReadOnlyRootFilesystem(target.Spec) {
			return denyResult(target, enabled, disabled, checkReadOnlyRootFilesystem, "containers must set securityContext.readOnlyRootFilesystem=true")
		}
	}

	if rules.NoPrivileged {
		if ok, name := hasPrivilegedContainer(target.Spec); ok {
			return denyResult(target, enabled, disabled, checkNoPrivileged, fmt.Sprintf("privileged containers are not allowed (container: %s)", name))
		}
	}

	if rules.NoHostPath {
		if ok, name := hasHostPathVolume(target.Spec); ok {
			return denyResult(target, enabled, disabled, checkNoHostPath, fmt.Sprintf("hostPath volumes are not allowed (volume: %s)", name))
		}
	}

	return allowResult(target, enabled, disabled)
}

func allowResult(target admissionTarget, enabled, disabled []string) evaluationResult {
	result := evaluationResult{
		Allowed: true,
	}
	result.Warnings = buildWarnings(enabled, disabled)
	result.AuditAnnotations = buildAuditAnnotations(target, enabled, disabled, "allow", "", "")
	return result
}

func denyResult(target admissionTarget, enabled, disabled []string, check, message string) evaluationResult {
	result := evaluationResult{
		Allowed:     false,
		DenyMessage: message,
		DenyCheck:   check,
	}
	result.Warnings = buildWarnings(enabled, disabled)
	result.AuditAnnotations = buildAuditAnnotations(target, enabled, disabled, "deny", check, message)
	return result
}

func buildWarnings(enabled, disabled []string) []string {
	if len(disabled) == 0 {
		return nil
	}
	if len(enabled) == 0 {
		return []string{"all policy checks disabled; allowing all requests"}
	}
	return []string{fmt.Sprintf("policy checks disabled: %s", strings.Join(disabled, ","))}
}

func buildAuditAnnotations(target admissionTarget, enabled, disabled []string, decision, denyCheck, denyMessage string) map[string]string {
	annotations := map[string]string{
		"admission.lab/decision":    decision,
		"admission.lab/target-kind": target.Kind,
	}

	if target.Name != "" {
		name := target.Name
		if target.Namespace != "" {
			name = target.Namespace + "/" + target.Name
		}
		annotations["admission.lab/target-name"] = name
	}

	if len(enabled) > 0 {
		annotations["admission.lab/checked"] = strings.Join(enabled, ",")
	}
	if len(disabled) > 0 {
		annotations["admission.lab/disabled"] = strings.Join(disabled, ",")
	}
	if denyCheck != "" {
		annotations["admission.lab/denied-check"] = denyCheck
	}
	if denyMessage != "" {
		annotations["admission.lab/deny-reason"] = denyMessage
	}

	return annotations
}

func enabledChecks(rules policyRules) []string {
	enabled := make([]string, 0, 5)
	if rules.OwnerLabel {
		enabled = append(enabled, checkOwnerLabel)
	}
	if rules.RunAsNonRoot {
		enabled = append(enabled, checkRunAsNonRoot)
	}
	if rules.ReadOnlyRootFilesystem {
		enabled = append(enabled, checkReadOnlyRootFilesystem)
	}
	if rules.NoPrivileged {
		enabled = append(enabled, checkNoPrivileged)
	}
	if rules.NoHostPath {
		enabled = append(enabled, checkNoHostPath)
	}
	return enabled
}

func disabledChecks(rules policyRules) []string {
	disabled := make([]string, 0, 5)
	if !rules.OwnerLabel {
		disabled = append(disabled, checkOwnerLabel)
	}
	if !rules.RunAsNonRoot {
		disabled = append(disabled, checkRunAsNonRoot)
	}
	if !rules.ReadOnlyRootFilesystem {
		disabled = append(disabled, checkReadOnlyRootFilesystem)
	}
	if !rules.NoPrivileged {
		disabled = append(disabled, checkNoPrivileged)
	}
	if !rules.NoHostPath {
		disabled = append(disabled, checkNoHostPath)
	}
	return disabled
}

func allContainersRunAsNonRoot(spec *corev1.PodSpec) bool {
	if spec == nil {
		return false
	}
	return forEachContainer(spec, func(sc *corev1.SecurityContext) bool {
		if sc != nil && sc.RunAsNonRoot != nil {
			return *sc.RunAsNonRoot
		}
		if spec.SecurityContext != nil && spec.SecurityContext.RunAsNonRoot != nil {
			return *spec.SecurityContext.RunAsNonRoot
		}
		return false
	})
}

func allContainersReadOnlyRootFilesystem(spec *corev1.PodSpec) bool {
	if spec == nil {
		return false
	}
	return forEachContainer(spec, func(sc *corev1.SecurityContext) bool {
		if sc == nil || sc.ReadOnlyRootFilesystem == nil {
			return false
		}
		return *sc.ReadOnlyRootFilesystem
	})
}

func hasPrivilegedContainer(spec *corev1.PodSpec) (bool, string) {
	if spec == nil {
		return false, ""
	}
	var name string
	found := !forEachContainerWithName(spec, func(containerName string, sc *corev1.SecurityContext) bool {
		if sc != nil && sc.Privileged != nil && *sc.Privileged {
			name = containerName
			return false
		}
		return true
	})
	return found, name
}

func hasHostPathVolume(spec *corev1.PodSpec) (bool, string) {
	if spec == nil {
		return false, ""
	}
	for _, volume := range spec.Volumes {
		if volume.HostPath != nil {
			return true, volume.Name
		}
	}
	return false, ""
}

func forEachContainer(spec *corev1.PodSpec, fn func(*corev1.SecurityContext) bool) bool {
	return forEachContainerWithName(spec, func(_ string, sc *corev1.SecurityContext) bool {
		return fn(sc)
	})
}

func forEachContainerWithName(spec *corev1.PodSpec, fn func(string, *corev1.SecurityContext) bool) bool {
	for _, c := range spec.InitContainers {
		if !fn(c.Name, c.SecurityContext) {
			return false
		}
	}
	for _, c := range spec.Containers {
		if !fn(c.Name, c.SecurityContext) {
			return false
		}
	}
	for _, c := range spec.EphemeralContainers {
		if !fn(c.Name, c.SecurityContext) {
			return false
		}
	}
	return true
}

func writeResponse(w http.ResponseWriter, review admissionv1.AdmissionReview, response *admissionv1.AdmissionResponse) {
	review.Response = response
	review.APIVersion = "admission.k8s.io/v1"
	review.Kind = "AdmissionReview"

	respBytes, err := json.Marshal(review)
	if err != nil {
		http.Error(w, "failed to serialize response", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}
