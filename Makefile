IMAGE ?= admission-controller-webhook:latest
KUBECTL ?= kubectl
LOAD_CMD ?= microk8s ctr image import -

.PHONY: build load deploy test test-extended

build:
	docker build -t $(IMAGE) .

load:
	docker save $(IMAGE) | $(LOAD_CMD)

deploy:
	$(KUBECTL) apply -f manifests/namespace-lab.yaml
	$(KUBECTL) apply -f manifests/webhook/namespace.yaml
	$(KUBECTL) apply -f manifests/webhook/configmap.yaml
	$(KUBECTL) apply -f manifests/webhook/cert-manager
	$(KUBECTL) apply -f manifests/webhook/deployment.yaml
	$(KUBECTL) apply -f manifests/webhook/service.yaml
	$(KUBECTL) apply -f manifests/webhook/webhook-configuration.yaml

test:
	bash scripts/test.sh

test-extended:
	bash scripts/test-extended.sh
