# Directory server development service

## Purpose

The directory server container is the live directory for local development. Dappy discovers its schema and reads and writes its entries.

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

The bootstrap stores the administrator DN as an `organizationalRole` entry. This allows the administrator profile in Dappy to open a normal LDAP entry page. The server keeps the Root DN password in its server configuration.

Dappy uses these environment settings in `compose.yaml`:

- `DAPPY_LDAP_URL`: LDAP server address
- `DAPPY_LDAP_BASE_DN`: directory search base
- `DAPPY_LDAP_BIND_DN`: account used for directory operations
- `DAPPY_LDAP_BIND_PASSWORD`: operation account password
- `DAPPY_LDAP_ADMIN_DN`: account allowed to sign in as administrator
- `DAPPY_LDAP_CA_FILE`: CA certificate used to verify directory server
- `DAPPY_TLS_CERT_FILE`: Dappy HTTPS certificate chain
- `DAPPY_TLS_KEY_FILE`: Dappy HTTPS private key
- `DAPPY_SECURE_COOKIES`: limits session cookies to HTTPS
- `DAPPY_REQUIRE_TLS`: stops startup when HTTPS or LDAPS is not configured

Warning: These values are public development values. Do not use them in another environment.

## Seed data

The file `deploy/ldap/bootstrap.ldif` creates a small base dataset. The script `deploy/ldap/generate-scale-ldif.sh` creates the scale dataset during the directory server image build.

The generated dataset contains:

- 1,008 fake people.
- 1,008 devices, with one device assigned to each person.
- 144 Groups, with seven Person members in each Group.
- 824 organizational units in two parallel seven-level hierarchies.
- 2,840 generated LDAP entries in total.

The small base dataset adds two more people, one more device, three Groups, and three organizational units. The Groups use `groupOfNames`, `groupOfUniqueNames`, and `posixGroup`.

A leaf path has this form:

```text
people or devices
  / region
  / division
  / department
  / team
  / shift
  / crew or machines
```

The People and Devices roots are the first hierarchy level. A device tree mirrors the matching person tree. Each device `owner` value points to its person entry.

The generated data is deterministic. Rebuilding the directory server image creates the same names, IDs, owners, and directory paths. The generated LDIF stays inside the container image. Git stores only the generator.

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

The current Compose file does not use a persistent LDAP volume. Stop and remove the container. Start it with `make container-up` to rebuild and reload the LDIF files.
