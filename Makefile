IMAGE ?= admission-controller-webhook:latest
KUBECTL ?= kubectl
LOAD_CMD ?= microk8s ctr image import -

.PHONY: build load deploy test

build:
	docker build -t $(IMAGE) .

load:
	docker save $(IMAGE) | $(LOAD_CMD)

deploy:
	$(KUBECTL) apply -f manifests/namespace-lab.yaml
	$(KUBECTL) apply -f manifests/webhook/namespace.yaml
	$(KUBECTL) apply -f manifests/webhook/cert-manager
	$(KUBECTL) apply -f manifests/webhook/deployment.yaml
	$(KUBECTL) apply -f manifests/webhook/service.yaml
	$(KUBECTL) apply -f manifests/webhook/webhook-configuration.yaml

test:
	$(KUBECTL) apply -f manifests/tests/pod-bad.yaml
	$(KUBECTL) apply -f manifests/tests/pod-good.yaml
