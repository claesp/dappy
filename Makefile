.PHONY: run test fmt check container-up container-down

run:
	go run ./cmd/dappy

test:
	go test ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

check:
	go vet ./...
	go test -race ./...

container-up:
	podman compose up --build

container-down:
	podman compose down
