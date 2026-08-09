# Development guide

## Requirements

- Go 1.26 or later
- Podman for container work
- A Compose provider for `podman compose`
- OpenSSL for local certificate work

## Common commands

Start the application:

```sh
make run
```

Format Go files:

```sh
make fmt
```

Run tests:

```sh
make test
```

Run static checks and race-enabled tests:

```sh
make check
```

Start the containers before you run the live LDAP test:

```sh
make certs
make container-up
make integration-test
```

See the [TLS guide](tls.md) before you open the container service in a browser.

## Add a web page

1. Add a route in `internal/web/server.go`.
2. Add a handler that reads from `directory.Store`.
3. Add a template in `internal/web/templates`.
4. Add an HTTP test.
5. Check the page at narrow and wide viewport sizes.

## Written language

Use short sentences. Use one instruction in each sentence. Use common words. Use active voice. Keep warnings before the action that can cause harm. These rules support simplified technical English.

## Dependency policy

Start with the standard library. Add a dependency only when it reduces security risk, protocol risk, or large maintenance work. Record the reason, license, maintenance state, and replacement cost in `STATUS.md`.
