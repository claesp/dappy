# LDIF export

LDIF is the LDAP Data Interchange Format. Dappy can show one directory entry as plain-text LDIF.

## Use the export

1. Open a Person, Group, Device, or general entry page.
2. Select **View LDIF**.
3. Copy the text to a file that has the `.ldif` extension.
4. Review the file before you use it.

You can use the file as input to a compatible tool. For example:

```sh
ldapadd -H ldaps://directory.example.test -D "cn=admin,dc=example,dc=test" -W -f entry.ldif
```

Change the server address and administrator name for your directory.

## Export limits

The export contains one add record. It includes the distinguished name, object classes, and writable fields that have values.

Dappy does not include these fields:

- Sensitive fields, such as passwords.
- Read-only fields that the server manages.
- Invalid attribute names.

The export uses base64 when an LDIF value is not safe as plain text. It folds lines that contain more than 76 bytes.

The destination server can have different schema rules. Always review the file before you use `ldapadd`.
