# Dappy

Dappy is a web application for OpenLDAP user and Linux computer management. It uses server-rendered HTML and does not use JavaScript.

The current release is a working prototype. It uses fake data in memory. Data resets when the server stops. An OpenLDAP development container is included, but the application does not connect to it yet.

## Current features

- Directory overview and health summary
- Search and status filters for people and computers
- View, create, edit, and delete people
- View, create, edit, and delete computers
- Responsive and accessible server-rendered interface
- Input validation and basic HTTP security headers
- Fake people and computer records
- Unit and HTTP tests
- Application and OpenLDAP container definitions

## Run locally

You need Go 1.26 or later.

```sh
make run
```

Open `http://localhost:8080`.

Run all checks:

```sh
make check
```

## Run in containers

You need Podman and a Compose provider.

```sh
make container-up
```

This starts Dappy on port `8080`. It also starts OpenLDAP on port `1389`. The LDAP data is for development only. Dappy continues to use its fake in-memory store in this release.

Stop the services:

```sh
make container-down
```

## Documentation

- [Architecture](docs/architecture.md)
- [Development guide](docs/development.md)
- [OpenLDAP development service](docs/openldap.md)
- [Project decisions and status](STATUS.md)

## Safety notice

Do not use this release for a production directory. It has no sign-in, authorization, persistent storage, audit log, CSRF protection, or live LDAP connection.
