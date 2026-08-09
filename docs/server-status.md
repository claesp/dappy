# Server status

## Open the page

Select the directory indicator at the lower left of the Dappy interface. The indicator shows the detected server name and its current state.

The state is **Online** when Dappy can bind and read the LDAP Root DSE and directory base. It is **Offline** when this live check fails.

## Server name

LDAP does not define one required server-name field. Dappy uses the first available value in this order:

1. Root DSE `vendorName`.
2. Directory base `o`.
3. Directory base `dc`.
4. The text **Directory server**.

The included development directory reports `Dappy Test` through its base organization entry.

## Reported information

The page shows:

- The LDAP connection address.
- The configured directory base.
- The schema entry location.
- Object class and attribute type counts.
- All attributes returned by the Root DSE.
- All attributes returned by the directory base entry.

Dappy does not show `userPassword` values. The page requires an authenticated administrator session.

Root DSE values can include supported LDAP versions, controls, extensions, SASL mechanisms, naming contexts, and server-specific features. Each LDAP server can report a different set of fields.

## Server software

Dappy shows server software only when the root server entry supplies `vendorName` or `vendorVersion`. The section caption uses “reported by OpenLDAP” only when one of those values names OpenLDAP. Dappy does not guess the software from schemas, ports, controls, or deployment settings.

## Administrator entry

Select the administrator profile at the lower left to open its normal directory entry page. The development bootstrap stores `cn=admin,dc=example,dc=test` as an `organizationalRole` entry. The server still controls its administrator password through the Root DN configuration.
