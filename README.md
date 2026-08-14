# Dappy

*LDAP Directory Manager. Made in Sweden.*

Dappy is a web application for directory user and Linux device management. It uses server-rendered HTML and does not use JavaScript.

The current release connects to a directory server. It reads the server schema and builds a directory browser and editor from that schema. It also gives focused views for people and devices when the server supports compatible entry types.

## Current features

- Directory overview and health summary
- Search and status filters for people and devices
- Server-side pagination for every LDAP entry table
- View, create, edit, and delete people
- Search Groups and view their members
- Links from Group members to Person pages
- View, create, edit, and delete devices
- Focused management for organizational units, organizations, and domains
- Bounded one-level navigation for large organizational hierarchies
- Responsive and accessible server-rendered interface
- Input validation and basic HTTP security headers
- Directory administrator sign-in
- Clickable administrator entry and live LDAP server status
- Conditional server-software identity when the server reports it
- Secure server-side sessions and form protection
- Live schema discovery and a generic entry editor
- Plain-text LDIF export for directory entities
- Naming, content, and placement rules when the LDAP server publishes them
- Friendly labels for well-known LDAP fields
- Consistent display of known directory acronyms such as LDAP, DSE, RFC, IP, NIS, and PKI
- HTTPS for the web interface and verified LDAPS for the directory server
- Unit and HTTP tests
- Application and directory server container definitions
- Multi-platform container builds for AMD64 and ARM64
- A repeatable scale dataset with more than 1,000 people and matching devices
- A SQLite operational database for managed roots and policy revisions
- A certificate manager with local storage and an external issuer boundary
- Versioned Device policy administration with JSON import and export
- Editable policy platforms, mappings, and typed settings
- Shared values and platform-specific policy values
- Immutable setting changes with inherited Policy revisions
- Repeatable development policies for multiple roots and scopes
- Replaceable Apple and Android policy mappings
- Managed-root administration and stable directory entry links
- Certificate inventory and administrator audit history

The Certificates page remains available at `/certificates`. The navigation menu hides this future feature.

## Run locally

You need Go 1.26 or later. This command starts the in-memory demonstration service over HTTP:

```sh
make run
```

Open `http://localhost:8080`.

The Podman configuration sets `DAPPY_SEED_DEVELOPMENT_DATA=true`. A new operational database then receives representative development Policies. Other deployments receive only the primary baseline unless they enable this setting.

Run `make container-up` to start the Podman services. The command can take about one minute on the first start because it waits for the directory health check. Press Control-C to stop both services.

Run all checks:

```sh
make check
```

## Run in containers

You need Podman, a Compose provider, and OpenSSL. Create the local certificates first:

```sh
make certs
```

Install the local root CA as described in the [TLS guide](docs/tls.md). Then start the services:

```sh
make container-up
```

This starts Dappy at `https://localhost:8443`. It starts the directory server with LDAPS on port `1636`. Sign in with administrator name `admin` and password `development-only`.

Stop the services:

```sh
make container-down
```

## Documentation

- [Architecture](docs/architecture.md)
- [Development guide](docs/development.md)
- [Directory server development service](docs/directory-server.md)
- [Device management foundation](docs/device-management.md)
- [Policy catalog and exchange format](docs/policy-catalog.md)
- [Operational database](docs/operational-database.md)
- [Certificate management](docs/certificate-management.md)
- [Logo design](docs/logo.md)
- [Interface language](docs/interface-language.md)
- [Schema-aware interface](docs/schema-discovery.md)
- [LDIF export](docs/ldif-export.md)
- [Release and container image](docs/releases.md)
- [Local TLS certificates](docs/tls.md)
- [Server status and administrator entry](docs/server-status.md)
- [Entry table pagination](docs/pagination.md)
- [Project decisions and status](STATUS.md)

## Safety notice

Do not use the development settings in production. They use a public password and a local development CA. Production use also needs protected secret storage, a restricted service account, persistent session storage, and an audit log.

## Project policies

- [Code of conduct](CODE_OF_CONDUCT.md)
- [Contribution guidelines](CONTRIBUTING.md)
- [Security policy](SECURITY.md)

## License

Dappy is available under the [MIT License](LICENSE). Copyright 2026 Dappy Maintainers.
