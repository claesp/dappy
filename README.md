# Dappy

Dappy is a web application for OpenLDAP user and Linux computer management. It uses server-rendered HTML and does not use JavaScript.

The current release connects to OpenLDAP. It reads the server schema and builds a directory browser and editor from that schema. It also gives focused views for people and computers when the server supports compatible entry types.

## Current features

- Directory overview and health summary
- Search and status filters for people and computers
- View, create, edit, and delete people
- View, create, edit, and delete computers
- Responsive and accessible server-rendered interface
- Input validation and basic HTTP security headers
- OpenLDAP administrator sign-in
- Secure server-side sessions and form protection
- Live schema discovery and a generic entry editor
- Friendly labels for well-known LDAP fields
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

This starts Dappy on port `8080`. It also starts OpenLDAP on port `1389`. Sign in with administrator name `admin` and password `development-only`.

Stop the services:

```sh
make container-down
```

## Documentation

- [Architecture](docs/architecture.md)
- [Development guide](docs/development.md)
- [OpenLDAP development service](docs/openldap.md)
- [Schema-aware interface](docs/schema-discovery.md)
- [Project decisions and status](STATUS.md)

## Safety notice

Do not use the development settings in production. They use plain LDAP and a public password. Production use also needs TLS termination, secret storage, a restricted service account, persistent session storage, and an audit log.
