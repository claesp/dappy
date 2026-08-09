.PHONY: run test integration-test fmt check container-up container-down

run:
	go run ./cmd/dappy

test:
	go test ./...

integration-test:
	DAPPY_TEST_LDAP_URL=ldap://localhost:1389 go test -tags=integration ./internal/directory

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

check:
	go vet ./...
	go test -race ./...

container-up:
	podman compose up --build

container-down:
	podman compose down
