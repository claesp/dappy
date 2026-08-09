# OpenLDAP development service

## Purpose

The OpenLDAP container is the live directory for local development. Dappy discovers its schema and reads and writes its entries.

## Start the service

Create the local certificates before the first start. See the [TLS guide](tls.md).

```sh
make certs
podman compose up ldap
```

The LDAP service is available at `ldaps://localhost:1636`. The plain LDAP port is not published.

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
- `DAPPY_LDAP_CA_FILE`: CA certificate used to verify OpenLDAP
- `DAPPY_TLS_CERT_FILE`: Dappy HTTPS certificate chain
- `DAPPY_TLS_KEY_FILE`: Dappy HTTPS private key
- `DAPPY_SECURE_COOKIES`: limits session cookies to HTTPS
- `DAPPY_REQUIRE_TLS`: stops startup when HTTPS or LDAPS is not configured

Warning: These values are public development values. Do not use them in another environment.

## Seed data

The file `deploy/ldap/bootstrap.ldif` creates people and computer organizational units. It adds two fake people and one fake computer object.

## Inspect the directory

Run this command inside the container:

```sh
podman compose exec ldap ldapsearch -x \
  -H ldaps://ldap:636 \
  -D cn=admin,dc=example,dc=test \
  -w development-only \
  -b dc=example,dc=test
```

## Reset the development data

The current Compose file does not use a persistent LDAP volume. Stop and remove the container. Start it again to reload the LDIF file.
