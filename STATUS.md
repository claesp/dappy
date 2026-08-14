# Project status

Last update: 2026-08-14

## Release state

Dappy connects to the included directory server. An administrator must sign in with a server administrator account. Dappy reads entries and schema information from the live server. People and device changes update the directory database.

Dappy detects Group object classes from the member attributes in the server schema. The Groups page supports search and pagination. A Group page shows its members. A Person member links to the matching Person page. Other distinguished-name members link to the general directory entry page. The overview shows the Group count and the first five Groups.

The Structure page lists every direct child entry. It identifies People, Groups, Devices, common containers, and other structural object classes from the discovered schema. Each row can browse child entries and open the matching detail page.

The general entry form lists optional capabilities in a bounded table. The table shows the human name, schema name, and server description. A user can select multiple capabilities without JavaScript.

Person, Group, Device, and general entry pages link to a plain-text LDIF export. The export contains one add record. It excludes sensitive and server-managed fields. It uses base64 encoding and line folding when LDIF requires them.

Dappy now has a device management foundation. It resolves policies across explicit managed directory roots and previews platform translations. Each Device has a read-only Management policy page. The initial baseline policy is stored in the operational database. The platform adapters remain previews. Dappy does not enroll or control Devices yet. The core model also permits future computer adapters for Microsoft, Apple, and Linux systems. See [Device management](docs/device-management.md).

Dappy now opens a private SQLite operational database. It stores managed roots and immutable policy revisions behind Device management repository interfaces. Dappy also has a certificate manager with a local issuer and local certificate repository. Its issuer boundary permits a future external certificate service. These foundations are not connected to enrollment yet.

Dappy now has server-rendered administration pages for Device policies, managed roots, the policy catalog, certificate inventory, and audit history. Policies support immutable revisions and portable JSON import and export. The versioned catalog maps generic intentions to Apple and Android fields and can be replaced through a validated JSON import. Stable `entryUUID` links are recorded when an administrator opens a Person or Device.

Administrators can add, edit, and delete catalog settings. They can also define platforms and edit the mapping from each setting to each available platform. A setting has a stable name, display name, value type, optional allowed values, single-value or list cardinality, and a platform value rule. Each catalog change creates a new stored catalog revision and an audit event.

Each Policy page has a separate Settings table. Administrators can add, edit, and delete values without using the Policy metadata form. Every change creates an immutable Policy revision and inherits the other settings. The setting picker supports search and pagination.

Settings support shared values, optional platform overrides, and values that are required for every mapped platform. Typed forms cover true-or-false values, text, whole and decimal numbers, versions, application identifiers, web addresses, dates, date-times, and durations. Lists accept one item per line. Server-side validation matches the selected type.

The Podman stack seeds a repeatable Policy dataset in a new operational database. It has two managed roots and Policies for root, container, Device, Person, and temporary-exception scopes. The data includes lists, Apple and Android values, Person-over-Device precedence, and an example disabled Policy. Other deployments receive only the primary baseline by default.

`make container-up` builds both images, starts the directory, and waits for its health check before it starts Dappy. This explicit gate is required because the local Podman Compose provider does not enforce the health condition in `depends_on`.

The navigation menu hides Certificates. The route and certificate code remain available for future work.

GitHub Actions builds the Dappy image for AMD64 and ARM64. Pull requests validate both image platforms without publishing. The default branch publishes an `edge` image. A Semantic Versioning tag such as `v0.1.0` publishes the exact Git tag and stable version aliases to GitHub Container Registry. Images include source, revision, version, creation-time, provenance, and software-bill-of-materials metadata. The same Git tag builds static Linux AMD64 and AArch64 binary archives, writes SHA-256 checksums, and creates a GitHub Release with those files.

Dappy uses the MIT License. The copyright holder is Dappy Maintainers.

The repository includes a short code of conduct, restricted contribution guidelines, a private security-reporting policy, a structured bug-report form, and a pull-request template. Blank public issues are disabled for external reporters.

Stored policy detail pages use the active catalog for setting display names. They show the stable setting name and stored value, including list values. Unknown setting names remain visible when a setting was removed from the active catalog.

Policy and Device Policy pages build their platform mapping tabs from the active catalog. One server-rendered tab is shown for each platform. The selected mapping uses a query parameter and does not need JavaScript. Long platform target names and their values use separate flexible columns and cannot overlap. The view helper can restrict output to one platform when Dappy can identify a Device platform.

Form section titles use normal content flow. They keep the same top spacing on catalog, Policy, directory, Person, and Device forms.

Person policies follow the owner link to each Device. They replace matching Device policy values. Values that are not set for the Person still inherit from the Device or directory hierarchy. Unowned Devices use their Device and hierarchy policies.

The release is suitable for local development and interface review. The container path uses local HTTPS and verified LDAPS. The development credentials and local certificate authority are not suitable for production.

## Main decisions

### Schema-driven directory

Dappy does not use one fixed LDAP schema as its main data model. It reads `objectClasses`, `attributeTypes`, `nameForms`, `dITContentRules`, and `dITStructureRules` from the subschema entry reported by the server. It resolves inherited required and optional fields. The generic directory editor uses those results.

The three DIT rule sets are optional. The included server does not publish them. Dappy uses them when another server supplies them. Synthetic tests cover their parsing and form restrictions. The server remains the final validator.

Well-known LDAP fields have friendly display labels. For example, `givenName` is shown as “First name.” Unknown fields remain available. Dappy creates a readable label from the LDAP name and shows the original name as secondary information.

Focused People, Groups, Devices, and Structure pages are convenience views. They use well-known classes only when the server reports them. Structure returns all direct children without an object-class filter. The general Directory pages support all structural and auxiliary classes.

Friendly names use two presentation-only tables. One maps common attributes and schema names to clear terms. The other preserves known abbreviations such as LDAP, DSE, RFC, CRL, IP, NIS, and PKI. Neither table changes LDAP names or schema behavior.

### LDAP dependency

Dappy uses `github.com/go-ldap/ldap/v3` version 3.4.14. The package uses the MIT license. The Go standard library has no LDAP client. The package provides tested LDAP encoding, escaping, Bind, search, schema access, and update operations. This value is greater than the maintenance and supply-chain cost of the dependency.

`go.sum` records module checksums. `go mod verify` passes.

### SQLite dependency

Dappy uses `modernc.org/sqlite` version 1.54.0 for its operational database. The Go standard library supplies `database/sql` but no SQLite driver. This driver is CGo-free and uses the BSD 3-Clause license. It keeps the static container build and supports race testing. Its indirect dependency tree is a material cost. Dappy therefore uses no object-relational mapper, query builder, or migration framework.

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

The visual design follows the main patterns seen in ChatGPT Learn on 2026-08-09: a white content canvas, a quiet light navigation area, thin borders, restrained shadows, generous spacing, rounded controls, compact navigation, and black primary actions. Dappy adds stable entity colors: violet for people, green for devices, amber for structure, and blue for general directory data. The interface remains server-rendered and does not require JavaScript.

The overview shows up to five People and five Devices. Both lists use the same row layout and navigation chevron.

The main navigation groups Structure, Directory, and Available fields under **Advanced**. Policies and Certificates form a separate group. Audit history is the final group.

The selected Dappy mark is based on refinement C5. Two Nordic cove curves use one shared path rotated 180 degrees. The SVG is white, grey, and black with increased negative space. CSS adds one bright purple current with a black outline when the interface displays the mark. See `docs/logo.md`.

The Structure page reads one parent location at a time with a one-level server query. It does not filter object classes. A normal link opens the children of that entry. A second link opens the matching Person, Group, Device, or general entry page. This bounds each result set and supports deep trees without loading the full directory. Color identifies common entry types.

Person, device, Structure, and general entry pages use one compact directory path component. It shows human-readable path names instead of a fixed-width directory address. Each valid ancestor links to that location in Structure, and the current entry remains plain text. Path links use the normal text color and gain an underline on hover. The Structure path is below its search controls, shows the parent followed by the current location, and keeps the Parent action with the path. Directory table rows are fully clickable without JavaScript. The overview greets the signed-in administrator by name when the server supplies one.

All fixed interface text was reviewed with Simplified Technical English principles. Instructions now use short sentences, direct verbs, and consistent directory terms. Empty states and error messages state the result directly. Text supplied by the directory server remains unchanged. See `docs/interface-language.md`.

The first accessibility review added consistent visible keyboard focus, larger row-action targets, focus-within tree outlines, small-screen tree stacking, and horizontally scrollable small-screen navigation. A full assistive-technology review is still required.

### TLS

The development container path uses HTTPS on port 8443 and LDAPS on port 1636. Dappy verifies the LDAP server name and certificate chain. The Go clients and servers require TLS 1.2 or later.

`scripts/generate-dev-certs.sh` uses OpenSSL. It creates a 10-year root CA, a 10-year intermediate CA, and separate server certificates. Private keys and certificates under `deploy/tls` are ignored by Git. The script refuses to replace an existing local CA unless the user passes `--force`.

### Service bind

Dappy uses a configured bind account for directory reads and writes after login. The development service uses the administrator account. A production service must use a restricted account and an external secret source.

### Scale test data

The development server image generates 1,008 people and 1,008 paired devices. It places them below 824 organizational units in parallel seven-level People and Devices hierarchies. The generator is deterministic and adds no application dependency. The imported directory has 1,010 people, 1,009 devices, and 826 organizational units after the small base dataset is included.

The scale dataset exposed the need for bounded entry tables. People, Devices, Directory, and Structure now request 50 entries at a time through the LDAP paged-results control. The Structure page is still a flat list and must not be the final hierarchy design for a large installation.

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
- Focused people and device workflows backed by directory server
- Focused organizational unit, organization, and domain workflow
- Container health and live integration tests
- Local development PKI, HTTPS, and verified LDAPS
- Deterministic large LDAP dataset with paired people and devices
- Server-side pagination for all LDAP entry tables, with links shown only when a target page is available
- Unit, HTTP, race, vet, and module-integrity checks

## Known limits

- Sessions are lost when the application restarts.
- Audit records cover management administration and focused Person, Device, and directory changes. Authentication events and generic read events are not recorded yet.
- The generic editor does not rename an existing distinguished name.
- Binary field values are read-only until a safe editor exists for their syntax.
- Focused People and Devices pages cover common schemas. Other schemas use the general Directory pages.
- The development server image is old and must be replaced or reviewed before production use.
- The Structure page is a bounded hierarchy browser, but it does not yet show sibling branches at the same time.

## Next work

1. Test the hierarchy with assistive technology and decide whether to add a multi-branch tree view.
2. Add entry rename and move operations.
3. Add role rules for delegated administrators.
4. Add persistent sessions and extend audit coverage to authentication events.
5. Add a production certificate and secret deployment design.
6. Add safe editors for selected binary and time syntaxes.
