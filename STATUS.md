# Project status

Last update: 2026-08-09

## Release state

Dappy connects to the included OpenLDAP service. An administrator must sign in with an OpenLDAP administrator account. Dappy reads entries and schema information from the live server. People and computer changes now update OpenLDAP.

The release is suitable for local development and interface review. The container path uses local HTTPS and verified LDAPS. The development credentials and local certificate authority are not suitable for production.

## Main decisions

### Schema-driven directory

Dappy does not use one fixed LDAP schema as its main data model. It reads `objectClasses`, `attributeTypes`, `nameForms`, `dITContentRules`, and `dITStructureRules` from the subschema entry reported by the server. It resolves inherited required and optional fields. The generic directory editor uses those results.

The three DIT rule sets are optional. The included OpenLDAP server does not publish them. Dappy uses them when another server supplies them. Synthetic tests cover their parsing and form restrictions. OpenLDAP remains the final validator.

Well-known LDAP fields have friendly display labels. For example, `givenName` is shown as “First name.” Unknown fields remain available. Dappy creates a readable label from the LDAP name and shows the original name as secondary information.

Focused People, Computers, and Structure pages are convenience views. They use well-known classes only when the server reports them. The Structure page covers `organizationalUnit`, `organization`, `domain`, and `dcObject`. The general Directory pages support other structural and auxiliary classes.

Friendly names use two presentation-only tables. One maps common attributes and schema names to clear terms. The other preserves known abbreviations such as LDAP, DSE, RFC, CRL, IP, NIS, and PKI. Neither table changes LDAP names or schema behavior.

### LDAP dependency

Dappy uses `github.com/go-ldap/ldap/v3` version 3.4.14. The package uses the MIT license. The Go standard library has no LDAP client. The package provides tested LDAP encoding, escaping, Bind, search, schema access, and update operations. This value is greater than the maintenance and supply-chain cost of the dependency.

`go.sum` records module checksums. `go mod verify` passes.

`govulncheck` reports no reachable vulnerabilities. It reports GO-2026-5932 in the indirect `golang.org/x/crypto/openpgp` package. Dappy and the LDAP client paths used by Dappy do not import or call that package. The advisory has no fixed release because the OpenPGP package is unmaintained. Review this result when the LDAP dependency changes.

### Authentication and sessions

Login performs an LDAP Bind with the configured administrator DN. Only that administrator DN can start a Dappy session in this release. Dappy does not store the login password in the session.

Session and form tokens use `crypto/rand`. Sessions are kept in process memory for eight hours. Cookies are HTTP-only and use strict same-site rules. The container service enables secure cookies and sends a strict transport security header.

The authenticated identity includes the encoded LDAP entry ID. The sidebar profile opens that entry through the general schema-driven detail page. The development bootstrap stores the Root DN as an `organizationalRole` so this link resolves to real LDAP data.

### Server status

The directory indicator performs a live LDAP read. It links to a protected status page with Root DSE values, directory-base values, connection metadata, and schema counts. Dappy uses a reported vendor name, organization, or domain component as the display name. A failed read changes the indicator to **Offline**. Password attributes are not displayed.

### TLS

The development container path uses HTTPS on port 8443 and LDAPS on port 1636. Dappy verifies the LDAP server name and certificate chain. The Go clients and servers require TLS 1.2 or later.

`scripts/generate-dev-certs.sh` uses OpenSSL. It creates a 10-year root CA, a 10-year intermediate CA, and separate server certificates. Private keys and certificates under `deploy/tls` are ignored by Git. The script refuses to replace an existing local CA unless the user passes `--force`.

### Service bind

Dappy uses a configured bind account for directory reads and writes after login. The development service uses the administrator account. A production service must use a restricted account and an external secret source.

### Scale test data

The OpenLDAP development image generates 1,008 people and 1,008 paired computers. It places them below 824 organizational units in parallel seven-level People and Computers hierarchies. The generator is deterministic and adds no application dependency. The imported directory has 1,010 people, 1,009 computers, and 826 organizational units after the small base dataset is included.

This dataset exposed the next interface work. People, computer, directory, and structure pages do not have pagination. The Structure page is also a flat list. These pages can create large HTML responses and must not be the final design for a large installation.

A local check with the full dataset returned about 621 KB for People, 669 KB for Computers, and 489 KB for Structure. All three pages worked, but each page rendered every matching entry. The Structure request took about 0.9 seconds on the development computer. These results confirm the need for bounded queries and progressive tree loading.

## Completed

- Live OpenLDAP connection and schema discovery
- Administrator login and logout
- Clickable administrator LDAP entry
- Live Root DSE and directory server status page
- Route protection, session rotation, and CSRF checks
- Generic directory search, detail, create, edit, and delete pages
- Structural and auxiliary entry type selection
- Inherited schema field resolution
- Optional naming, content, and placement rule handling
- Protection for server-controlled and unsupported binary fields
- Focused people and computer workflows backed by OpenLDAP
- Focused organizational unit, organization, and domain workflow
- Container health and live integration tests
- Local development PKI, HTTPS, and verified LDAPS
- Deterministic large LDAP dataset with paired people and computers
- Unit, HTTP, race, vet, and module-integrity checks

## Known limits

- Sessions are lost when the application restarts.
- The application does not write an audit log.
- The generic editor does not rename an existing distinguished name.
- Binary field values are read-only until a safe editor exists for their syntax.
- Focused People and Computers pages cover common schemas. Other schemas use the general Directory pages.
- The development OpenLDAP image is old and must be replaced or reviewed before production use.
- Large result pages do not have pagination or result limits.
- The Structure page does not yet present organizational units as a tree.

## Next work

1. Design a scalable organizational tree with bounded LDAP queries.
2. Add pagination to large people, computer, and directory results.
3. Add entry rename and move operations.
4. Add role rules for delegated administrators.
5. Add persistent sessions and audit records.
6. Add a production certificate and secret deployment design.
7. Add safe editors for selected binary and time syntaxes.
