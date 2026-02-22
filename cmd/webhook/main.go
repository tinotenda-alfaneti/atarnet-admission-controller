package main

import (
	"crypto/tls"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"os"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func main() {
	addr := flag.String("addr", ":8443", "listen address")
	certFile := flag.String("tls-cert-file", "/tls/tls.crt", "TLS cert file")
	keyFile := flag.String("tls-private-key-file", "/tls/tls.key", "TLS key file")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/validate-pods", validatePods)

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

func validatePods(w http.ResponseWriter, r *http.Request) {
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

	if ct := r.Header.Get("Content-Type"); ct != "application/json" {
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

	if review.Request.Kind.Kind != "Pod" {
		response.Allowed = true
		writeResponse(w, review, response)
		return
	}

	var pod corev1.Pod
	if err := json.Unmarshal(review.Request.Object.Raw, &pod); err != nil {
		response.Allowed = false
		response.Result = &metav1.Status{Message: "could not decode pod"}
		writeResponse(w, review, response)
		return
	}

	allowed, msg := evaluatePod(&pod)
	response.Allowed = allowed
	if !allowed {
		response.Result = &metav1.Status{Message: msg}
	}

	log.Printf("validated pod %s/%s allowed=%v", pod.Namespace, pod.Name, allowed)
	writeResponse(w, review, response)
}

func evaluatePod(pod *corev1.Pod) (bool, string) {
	if pod.Labels == nil {
		return false, "pods must have label: owner"
	}
	if _, ok := pod.Labels["owner"]; !ok {
		return false, "pods must have label: owner"
	}

	for _, c := range pod.Spec.Containers {
		if c.SecurityContext == nil || c.SecurityContext.RunAsNonRoot == nil || !*c.SecurityContext.RunAsNonRoot {
			return false, "containers must set securityContext.runAsNonRoot=true"
		}
	}

	return true, ""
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
