# Architecture

## Purpose

Dappy gives an administrator one web interface for OpenLDAP people and Linux computer objects.

## Current request flow

```text
Browser
  -> Go HTTP router
  -> Page handler and validation
  -> directory.Store interface
  -> MemoryStore with fake data
  -> Go HTML template
  -> Browser
```

The browser loads one local CSS file. It does not load or run JavaScript.

## Packages

`cmd/dappy` starts the HTTP service.

`internal/directory` owns the people and computer models. It also defines the storage interface and the fake store.

`internal/web` owns routes, validation, templates, and static files.

## Data model

A person has a directory ID, username, name, contact details, work details, status, groups, and account dates.

A computer has a directory ID, host names, network address, operating system, owner, location, status, last seen time, and description.

The fake model is broader than the current seed LDIF. The exact LDAP attribute mapping is deferred until the target directory schema is known.

## Security boundary

This prototype does not have a production security boundary. It listens on plain HTTP and trusts every request. Basic response headers reduce browser risk, but they do not replace authentication, authorization, TLS, CSRF protection, and audit records.

## Planned LDAP design

Add an `LDAPStore` that implements `directory.Store`. Keep LDAP distinguished names and schema mapping inside that package. The web package must not build LDAP filters or distinguished names.

Use escaped LDAP filters and distinguished names. Use TLS certificate checks. Use a restricted service account. Make destructive operations explicit and record all changes in an audit log.
