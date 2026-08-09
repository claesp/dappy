# Project status

Last update: 2026-08-09

## Release state

The first prototype is complete. It provides a full server-rendered workflow for fake people and computer data. It is suitable for interface review and local development. It is not suitable for production use.

## Decisions

### Server-rendered interface

The application uses Go `html/template`, standard HTML forms, and CSS. It uses no JavaScript. Each action returns a full page or redirects to a new page. This meets the current user interface needs with low complexity.

### Go dependencies

The application uses only the Go standard library. No external Go package gives enough value in the current prototype. This decision must be reviewed when live LDAP support is added. LDAP protocol and password controls are not good candidates for a new custom implementation.

### Storage boundary

The `directory.Store` interface separates the web application from storage. `MemoryStore` is the current implementation. A later `LDAPStore` can implement the same operations.

### Fake data

Fake people and computers are created at process start. Changes are not saved after a restart. The data uses the reserved `.test` domain.

### OpenLDAP container

The Compose file provides an optional OpenLDAP service with a small LDIF data set. It supports integration work in the next phase. The application does not send data to this service yet.

### Visual direction

The interface uses a dark fixed navigation area, high-contrast content cards, clear account states, compact tables, and responsive forms. The layout changes to a top navigation area on small screens. The design favors quick scanning and common directory tasks.

## Completed

- New Go module and Git repository structure
- People and computer data models
- Thread-safe fake data store
- Overview, list, detail, create, edit, and delete pages
- Search and status filters
- Server-side validation
- Responsive CSS with no remote assets
- HTTP security headers and health route
- Unit and request tests
- Application container build
- OpenLDAP development container and seed LDIF
- Initial operator and developer documents

## Known limits

- No authentication or role-based access control
- No live LDAP connection
- No data persistence
- No CSRF token checks
- No audit history
- No group management pages
- Delete forms do not have an interactive confirmation because the interface has no JavaScript
- The OpenLDAP container image must be reviewed before production use

## Next work

1. Define the LDAP base DNs, object classes, attributes, and access rules for the target environment.
2. Select and review a maintained Go LDAP client.
3. Add a read-only LDAP connection and integration tests.
4. Add secure sign-in, sessions, roles, CSRF protection, and audit records.
5. Add group management and bulk actions.
6. Add password set and reset flows with secure LDAP controls.
7. Perform accessibility and browser tests.
