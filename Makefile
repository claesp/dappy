.PHONY: run certs test integration-test fmt check container-up container-down

run:
	go run ./cmd/dappy

certs:
	./scripts/generate-dev-certs.sh

test:
	go test ./...

integration-test:
	DAPPY_TEST_LDAP_URL=ldaps://localhost:1636 DAPPY_TEST_LDAP_CA_FILE=$(CURDIR)/deploy/tls/ca/root-ca.crt go test -tags=integration ./internal/directory

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

check:
	go vet ./...
	go test -race ./...

container-up:
	podman compose up --build

container-down:
	podman compose down
