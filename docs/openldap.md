# OpenLDAP development service

## Purpose

The OpenLDAP container is a development target for later integration. The Dappy application does not connect to it in the current release.

## Start the service

```sh
podman compose up ldap
```

The LDAP service is available at `ldap://localhost:1389`.

Development settings:

- Base DN: `dc=example,dc=test`
- Administrator DN: `cn=admin,dc=example,dc=test`
- Administrator password: `development-only`

Warning: These values are public development values. Do not use them in another environment.

## Seed data

The file `deploy/ldap/bootstrap.ldif` creates people and computer organizational units. It adds two fake people and one fake computer object.

## Inspect the directory

Run this command inside the container:

```sh
podman compose exec ldap ldapsearch -x \
  -H ldap://localhost \
  -D cn=admin,dc=example,dc=test \
  -w development-only \
  -b dc=example,dc=test
```

## Reset the development data

The current Compose file does not use a persistent LDAP volume. Stop and remove the container. Start it again to reload the LDIF file.
