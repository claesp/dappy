# Operational database

## Storage decision

Standard LDAP schemas can store much of the directory model. RFC 4519 defines the `device` object class. It can contain a serial number, owner, organization, location, and description. LDAP also supplies standard People, groups, and organizational containers.

An LDAP server can load a custom schema. This makes it technically possible to store policies and management records in LDAP. Dappy does not use this approach for operational Device management data.

Device management needs command queues, retries, enrollment tokens, policy revisions, status reports, and audit events. These records change often and need transactions. Apple also requires a service to keep commands until the Device reports a final result. Declarative management needs a persistent synchronization token for each Device and Person.

Dappy therefore uses this boundary:

- LDAP stores People, Devices, groups, ownership, and hierarchy.
- The operational database stores policies, revisions, enrollment state, commands, reports, and audit records.
- A stable LDAP identifier, such as `entryUUID`, links the two stores.
- A distinguished name is kept as display and diagnostic data. It is not the only link because a directory move changes it.

References:

- [LDAP schema for user applications](https://datatracker.ietf.org/doc/html/rfc4519)
- [LDAP directory models and schema](https://datatracker.ietf.org/doc/html/rfc4512)
- [Apple command processing](https://developer.apple.com/documentation/devicemanagement/sending-mdm-commands-to-a-device)
- [Apple declarative management integration](https://developer.apple.com/documentation/devicemanagement/integrating-declarative-management)

## First implementation

Dappy uses SQLite for the first implementation. Set the file with `DAPPY_DATABASE_PATH`. The default local path is `data/dappy.db`. Podman stores the file in the `dappy-data` volume.

The database starts with these records:

- Managed directory roots.
- Immutable policy revisions.
- Ordered settings for each policy revision.
- Shared and platform-specific setting values.
- Applied schema versions.
- Stable directory links.
- Imported policy catalogs.
- Administrator audit events.

Dappy adds the configured directory base as the first managed root. It also adds one initial baseline policy when the database has no policy for that root. Administrators can add more roots and manage policy revisions in the interface.

## Development seed

Set `DAPPY_SEED_DEVELOPMENT_DATA=true` to seed a new database with representative local data. The included Podman configuration enables this setting.

The seed contains:

- The full directory root and the Nordic Device subtree as managed roots.
- Root and container Policies.
- Policies for the first generated Device and its Person owner.
- Shared values, Apple and Android values, and application lists.
- A Person value that replaces a matching Device value.
- A disabled temporary exception.

The seed is repeatable. Dappy adds it only when a managed root has no Policies. It does not overwrite administrator changes. LDAP remains the source for the generated People, Devices, ownership links, and hierarchy.

SQL uses Go's standard `database/sql` package. Queries use parameters and accept a `context.Context`. Schema changes run in transactions. Dappy uses no object-relational mapper and no migration framework.

The setting value column also reads the earlier scalar and list formats. New platform-specific values use a versioned JSON representation in the same column. This preserves existing SQLite databases and does not require a schema migration.

## Dependency decision

SQLite needs a database driver. The Go standard library does not include one.

Dappy uses `modernc.org/sqlite` version 1.54.0. It is a CGo-free Go translation of SQLite and uses the BSD 3-Clause license. It preserves the current static build with `CGO_ENABLED=0`.

The driver has several indirect dependencies. This is a material cost. It remains the only new database dependency. Dappy does not add an object-relational mapper, query builder, or migration package.

Use `go mod verify` and `govulncheck` after a dependency change.

## Database replacement

The `management.RootRepository` and `management.PolicyRepository` interfaces are independent of SQLite. A later database adapter must implement these interfaces.

The SQLite implementation is in `internal/database`. Do not expose SQLite types outside this package.
