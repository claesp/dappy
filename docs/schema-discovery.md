# Schema-aware interface

## How discovery works

1. Dappy reads the root server entry.
2. It gets the `subschemaSubentry` value.
3. It reads object class and attribute type definitions from that entry.
4. It follows parent object classes.
5. It builds a list of required and optional fields for each entry.

This process follows the LDAP directory model in RFC 4512.

## Friendly labels

Dappy has a small presentation table for common fields. The table changes labels only. It does not add or remove a field.

Examples:

| LDAP field | Interface label |
| --- | --- |
| `givenName` | First name |
| `sn` | Last name |
| `uidNumber` | Linux user ID |
| `gidNumber` | Primary group ID |
| `homeDirectory` | Home folder |
| `ipHostNumber` | Network address |

For an unknown field such as `buildingAccessCode`, Dappy shows “Building access code.” It also shows `buildingAccessCode` below the label.

## General directory pages

Use **Directory** to browse all entries below the configured base. Use **Add entry** to select any active structural entry type. You can also select auxiliary types. The next page shows the combined fields.

OpenLDAP can apply rules that are not present in the object class definition. If it rejects a change, Dappy keeps the form values and shows a short error.

## Standards used

- [RFC 4512](https://www.rfc-editor.org/rfc/rfc4512.html) defines LDAP schema descriptions and subschema discovery.
- [RFC 2798](https://www.rfc-editor.org/rfc/rfc2798.html) defines the common `inetOrgPerson` type.
- [RFC 2307](https://www.rfc-editor.org/rfc/rfc2307.html) defines common Linux account and network host types.
