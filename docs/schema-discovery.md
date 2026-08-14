# Schema-aware interface

## How discovery works

1. Dappy reads the root server entry.
2. It gets the `subschemaSubentry` value.
3. It reads object classes and attribute types from that entry.
4. It reads naming, content, and placement rules when they are present.
5. It follows parent object classes.
6. It builds a list of required and optional fields for each entry.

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

Dappy also has a small table for known technical abbreviations. It keeps terms such as LDAP, DSE, RFC, CRL, IP, NIS, and PKI in uppercase. This table changes display text only. The original LDAP name remains unchanged.

## Directory structure

Use **Structure** to browse all direct child entries. Dappy identifies People, Groups, Devices, common containers, and other structural object classes from the live schema. Each row can open its children and its matching detail page. Add and edit pages also come from the live schema. This allows a server to add its own fields and rules.

## General directory pages

Use **Directory** to browse all entries below the configured base. Use **Add entry** to select any active structural entry type. You can also select auxiliary types. The next page shows the combined fields.

Naming rules can require one or more fields in an entry name. Content rules can add or block fields and auxiliary entry types. Placement rules can limit the parent of an entry. Dappy applies these rules when the server publishes them.

An LDAP server does not have to publish these optional rule sets. If a rule set is absent, Dappy uses the available object class rules. The server remains the final validator for server-specific rules. If it rejects a change, Dappy keeps the form values and shows a short error.

## Standards used

- [RFC 4512](https://www.rfc-editor.org/rfc/rfc4512.html) defines LDAP schema descriptions and subschema discovery.
- [RFC 2798](https://www.rfc-editor.org/rfc/rfc2798.html) defines the common `inetOrgPerson` type.
- [RFC 2307](https://www.rfc-editor.org/rfc/rfc2307.html) defines common Linux account and network host types.
