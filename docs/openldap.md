# OpenLDAP development service

## Purpose

The OpenLDAP container is the live directory for local development. Dappy discovers its schema and reads and writes its entries.

## Start the service

```sh
podman compose up ldap
```

The LDAP service is available at `ldap://localhost:1389`.

Development settings:

- Base DN: `dc=example,dc=test`
- Administrator DN: `cn=admin,dc=example,dc=test`
- Administrator password: `development-only`

Dappy uses these environment settings in `compose.yaml`:

- `DAPPY_LDAP_URL`: LDAP server address
- `DAPPY_LDAP_BASE_DN`: directory search base
- `DAPPY_LDAP_BIND_DN`: account used for directory operations
- `DAPPY_LDAP_BIND_PASSWORD`: operation account password
- `DAPPY_LDAP_ADMIN_DN`: account allowed to sign in as administrator
- `DAPPY_SECURE_COOKIES`: set to `true` behind production HTTPS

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
