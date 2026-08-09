# Project status

Last update: 2026-08-09

## Release state

Dappy connects to the included OpenLDAP service. An administrator must sign in with an OpenLDAP administrator account. Dappy reads entries and schema information from the live server. People and computer changes now update OpenLDAP.

The release is suitable for local development and interface review. The development credentials and plain LDAP connection are not suitable for production.

## Main decisions

### Schema-driven directory

Dappy does not use one fixed LDAP schema as its main data model. It reads `objectClasses` and `attributeTypes` from the subschema entry reported by the server. It resolves inherited required and optional fields. The generic directory editor uses those results.

Well-known LDAP fields have friendly display labels. For example, `givenName` is shown as “First name.” Unknown fields remain available. Dappy creates a readable label from the LDAP name and shows the original name as secondary information.

Focused People and Computers pages are convenience views. They use `inetOrgPerson`, `posixAccount`, `device`, and `ipHost` only when the server reports those classes. The general Directory pages support other structural and auxiliary classes.

### LDAP dependency

Dappy uses `github.com/go-ldap/ldap/v3` version 3.4.14. The package uses the MIT license. The Go standard library has no LDAP client. The package provides tested LDAP encoding, escaping, Bind, search, schema access, and update operations. This value is greater than the maintenance and supply-chain cost of the dependency.

`go.sum` records module checksums. `go mod verify` passes.

`govulncheck` reports no reachable vulnerabilities. It reports GO-2026-5932 in the indirect `golang.org/x/crypto/openpgp` package. Dappy and the LDAP client paths used by Dappy do not import or call that package. The advisory has no fixed release because the OpenPGP package is unmaintained. Review this result when the LDAP dependency changes.

### Authentication and sessions

Login performs an LDAP Bind with the configured administrator DN. Only that administrator DN can start a Dappy session in this release. Dappy does not store the login password in the session.

Session and form tokens use `crypto/rand`. Sessions are kept in process memory for eight hours. Cookies are HTTP-only and use strict same-site rules. Production HTTPS must enable secure cookies.

### Service bind

Dappy uses a configured bind account for directory reads and writes after login. The development service uses the administrator account. A production service must use a restricted account and an external secret source.

## Completed

- Live OpenLDAP connection and schema discovery
- Administrator login and logout
- Route protection, session rotation, and CSRF checks
- Generic directory search, detail, create, edit, and delete pages
- Structural and auxiliary entry type selection
- Inherited schema field resolution
- Protection for server-controlled and unsupported binary fields
- Focused people and computer workflows backed by OpenLDAP
- Container health and live integration tests
- Unit, HTTP, race, vet, and module-integrity checks

## Known limits

- Sessions are lost when the application restarts.
- The application does not write an audit log.
- The development connection uses plain LDAP.
- The generic editor does not rename an existing distinguished name.
- Binary field values are read-only until a safe editor exists for their syntax.
- DIT content rules and name forms are not yet used to restrict forms. OpenLDAP remains the final schema validator.
- Focused People and Computers pages cover common schemas. Other schemas use the general Directory pages.
- The development OpenLDAP image is old and must be replaced or reviewed before production use.

## Next work

1. Read DIT content rules and name forms when a server supplies them.
2. Add entry rename and move operations.
3. Add role rules for delegated administrators.
4. Add persistent sessions and audit records.
5. Add LDAPS and StartTLS integration tests.
6. Add safe editors for selected binary and time syntaxes.
