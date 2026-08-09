# Project status

Last update: 2026-08-09

## Release state

Dappy connects to the included directory server. An administrator must sign in with a server administrator account. Dappy reads entries and schema information from the live server. People and computer changes update the directory database.

The release is suitable for local development and interface review. The container path uses local HTTPS and verified LDAPS. The development credentials and local certificate authority are not suitable for production.

## Main decisions

### Schema-driven directory

Dappy does not use one fixed LDAP schema as its main data model. It reads `objectClasses`, `attributeTypes`, `nameForms`, `dITContentRules`, and `dITStructureRules` from the subschema entry reported by the server. It resolves inherited required and optional fields. The generic directory editor uses those results.

The three DIT rule sets are optional. The included server does not publish them. Dappy uses them when another server supplies them. Synthetic tests cover their parsing and form restrictions. The server remains the final validator.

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

The status page uses `vendorName` and `vendorVersion` only when the root server entry reports them. It shows the reported software value in the summary. It says **reported by OpenLDAP** only when one of those self-reported values contains `OpenLDAP`. It does not infer server software from ports, schema, controls, image names, or configuration. The included development server does not currently publish either vendor field, so its page keeps the generic wording.

### Interface language and visual direction

The interface describes the system as a **directory**, **server**, or **database**. It does not expose the development server product name. Protocol and schema names remain visible only when they help an administrator understand exact server data.

The official project title is **Dappy**. The official byline is **LDAP Directory Manager. Made in Sweden.** The byline appears on the sign-in page and in the README. It is not repeated throughout the application.

The visual design follows the main patterns seen in ChatGPT Learn on 2026-08-09: a white content canvas, a quiet light navigation area, thin borders, restrained shadows, generous spacing, rounded controls, compact navigation, and black primary actions. Dappy adds stable entity colors: violet for people, green for computers, amber for structure, and blue for general directory data. The interface remains server-rendered and does not require JavaScript.

The Dappy brand mark is an original curved SVG. Nordic coast, sail, sea, and carved-loop forms create an abstract letter **D**. A white-to-grey gradient suggests silver and winter light. Purple is the only accent color. The mark avoids straight directory-tree lines and human-like symmetry. See `docs/logo.md`.

A separate review sheet contains 12 black-and-white wordmark studies. It is available at `/static/logo-concepts.svg` in the development application. These studies do not replace the current logo. Select at most three concepts before the next design round. See `docs/branding/README.md`.

The wordmark review favored concept 06, with interest in 08 and the idea behind 03. A second sheet therefore tests nine standalone symbols in ripple, open-loop, and compact-fjord families. It is available at `/static/logo-symbol-concepts.svg`. The production logo remains unchanged during review.

A third sheet combines F2 and R2 with selected ideas from R1 and O3. Six candidates use asymmetrical coast curls, unequal currents, and opposing coves. The designs avoid common audio-wave, radio-arc, infinity-loop, and plain-spiral constructions. The sheet is available at `/static/logo-refinement-concepts.svg`. This is a visual-similarity review, not legal trademark clearance.

The Structure page reads one parent location at a time with a one-level server query. A normal link opens each child location. This bounds each result set and supports deep trees without loading the full directory. Amber marks organizational units. Blue marks organizations and domains.

The current directory path appears in a prominent location card above the search controls. It uses normal interface text, supports long wrapped paths on small screens, and keeps the Parent action with the location context.

All fixed interface text was reviewed with Simplified Technical English principles. Instructions now use short sentences, direct verbs, and consistent directory terms. Empty states and error messages state the result directly. Text supplied by the directory server remains unchanged. See `docs/interface-language.md`.

The first accessibility review added consistent visible keyboard focus, larger row-action targets, focus-within tree outlines, mobile tree stacking, and horizontally scrollable mobile navigation. A full assistive-technology review is still required.

### TLS

The development container path uses HTTPS on port 8443 and LDAPS on port 1636. Dappy verifies the LDAP server name and certificate chain. The Go clients and servers require TLS 1.2 or later.

`scripts/generate-dev-certs.sh` uses OpenSSL. It creates a 10-year root CA, a 10-year intermediate CA, and separate server certificates. Private keys and certificates under `deploy/tls` are ignored by Git. The script refuses to replace an existing local CA unless the user passes `--force`.

### Service bind

Dappy uses a configured bind account for directory reads and writes after login. The development service uses the administrator account. A production service must use a restricted account and an external secret source.

### Scale test data

The development server image generates 1,008 people and 1,008 paired computers. It places them below 824 organizational units in parallel seven-level People and Computers hierarchies. The generator is deterministic and adds no application dependency. The imported directory has 1,010 people, 1,009 computers, and 826 organizational units after the small base dataset is included.

The scale dataset exposed the need for bounded entry tables. People, Computers, Directory, and Structure now request 50 entries at a time through the LDAP paged-results control. The Structure page is still a flat list and must not be the final hierarchy design for a large installation.

LDAP paging cookies can be connection-specific. Dappy replays earlier pages on one short-lived connection and retains only the requested page. This bounds memory use but makes a late page cost more LDAP requests. Narrow tree searches will reduce that cost.

## Completed

- Live directory server connection and schema discovery
- Administrator login and logout
- Clickable administrator LDAP entry
- Live Root DSE and directory server status page
- Route protection, session rotation, and CSRF checks
- Generic directory search, detail, create, edit, and delete pages
- Structural and auxiliary entry type selection
- Inherited schema field resolution
- Optional naming, content, and placement rule handling
- Protection for server-controlled and unsupported binary fields
- Focused people and computer workflows backed by directory server
- Focused organizational unit, organization, and domain workflow
- Container health and live integration tests
- Local development PKI, HTTPS, and verified LDAPS
- Deterministic large LDAP dataset with paired people and computers
- Server-side pagination for all LDAP entry tables
- Unit, HTTP, race, vet, and module-integrity checks

## Known limits

- Sessions are lost when the application restarts.
- The application does not write an audit log.
- The generic editor does not rename an existing distinguished name.
- Binary field values are read-only until a safe editor exists for their syntax.
- Focused People and Computers pages cover common schemas. Other schemas use the general Directory pages.
- The development server image is old and must be replaced or reviewed before production use.
- The Structure page is a bounded hierarchy browser, but it does not yet show sibling branches at the same time.

## Next work

1. Test the hierarchy with assistive technology and decide whether to add a multi-branch tree view.
2. Add entry rename and move operations.
3. Add role rules for delegated administrators.
4. Add persistent sessions and audit records.
5. Add a production certificate and secret deployment design.
6. Add safe editors for selected binary and time syntaxes.
