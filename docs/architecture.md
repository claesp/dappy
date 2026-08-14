# Architecture

## Request flow

```text
Browser
  -> HTTPS
  -> authentication and form protection
  -> Go HTTP handler
  -> directory.Store
  -> verified LDAPS Bind, search, or update
  -> directory server
  -> schema-aware HTML template
  -> Browser
```

The browser loads one local CSS file. It does not run JavaScript.

## Packages

`cmd/dappy` reads settings and starts the HTTP service.

`internal/auth` creates secure session and form tokens. It stores sessions in memory.

`internal/directory` owns LDAP access, schema parsing, friendly field names, and focused People, Group, and Device adapters.

Dappy does not use a fixed list of Group object classes. It finds schema classes that permit `member`, `uniqueMember`, or `memberUid`. Distinguished-name members link to People or general directory entries. Username members link to People when Dappy can resolve the username.

`internal/web` owns routes, validation, templates, and static files.

`internal/management` owns root-aware Device policy inheritance and platform translation. It does not connect to a device management provider.

The active policy catalog is a versioned document. It defines platforms, settings, value types, cardinality, and platform mappings. Catalog administration writes a complete new revision for each change. This keeps import and export independent from the SQLite layout.

`internal/database` implements the operational database with SQLite. The Device management package owns its repository interfaces, so a later database adapter does not expose SQLite to policy code.

`internal/pki` owns certificate request creation, issuer integration, and certificate storage. Its issuer interface supports a local certificate authority now and an external certificate service later.

`internal/audit` owns the database-independent audit event contract. Administrative policy, root, and catalog changes create audit events.

## Device management boundary

LDAP supplies People, Devices, ownership, groups, and hierarchy. Device management policies and operational state use a separate database. Policies name a managed directory root. The resolver selects the most specific matching root and does not combine policies from different roots. A Device policy replaces broader hierarchy values. A policy for the Device owner then replaces matching Device values. Unspecified values continue to inherit from broader scopes. A Device without an owner skips the Person scope.

Each platform uses a separate adapter. The first Apple and Android adapters produce previews only. See `docs/device-management.md`.

## Schema boundary

The directory server is the source of truth for fields and entry types. Dappy reads the subschema location from the root server entry. It then reads object classes, attribute types, naming rules, content rules, and placement rules.

The generic editor resolves class inheritance. It combines required and optional fields from every selected structural and auxiliary class. It includes existing fields even when a class definition does not list them. This prevents data loss for local extensions.

Dappy applies the optional rules when the server publishes them. A server can omit these rule sets. Dappy then uses the object class definitions and lets directory server perform final validation.

Dappy does not decode an unknown binary syntax. It keeps that field read-only. The server performs final validation for server-specific constraints.

## Security boundary

Every management page requires an authenticated session. The login password is used for one LDAP Bind and is then discarded. A separate configured account performs later directory operations.

Every state-changing form includes a session-bound token. Session identifiers and form tokens use cryptographically secure random bytes. LDAP filters, names, and distinguished names use the escaping functions from the LDAP client.

The container setup uses HTTPS for the browser connection and verified LDAPS for the directory connection. Dappy requires TLS 1.2 or later. The HTTPS response includes a strict transport security header. Development certificates form a root, intermediate, and server certificate chain.

## Server discovery

Dappy reads the Root DSE and the configured directory base for the server status page. It does not use a fixed Root DSE field list. The page can therefore show vendor-specific server capabilities. It omits password values.

The sidebar performs the same live read before it renders. A successful read shows the detected server name and **Online**. A failed read shows **Directory server** and **Offline**.

## Result paging

People, Devices, Directory, and Structure use the LDAP paged-results control. Each request returns at most 50 entries. Dappy keeps LDAP paging cookies on one LDAP connection because some servers reject a cookie on a different connection. The browser receives an opaque Dappy cursor and normal Previous and Next links.
