SHELL := /bin/bash

.PHONY: test test-docs test-operator test-hitl test-manifests build-operator build-hitl

test: test-docs test-operator test-hitl test-manifests

test-docs:
	scripts/validate-docs.py

test-operator:
	cd operator && go test ./...

test-hitl:
	cd operator && go test ./internal/hitl ./internal/controller

test-manifests:
	kubectl apply --dry-run=client \
		-f operator/config/crd/bases \
		-f operator/config/runtimeclass \
		-f operator/config/namespaces \
		-f operator/config/networkpolicy \
		-f operator/config/rbac \
		-f operator/config/hitl \
		-f operator/config/policy \
		-f operator/config/manager

build-operator:
	cd operator && go build ./...

build-hitl:
	cd operator && go build ./cmd/hitl
