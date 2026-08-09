# Policy catalog and exchange format

## Purpose

Dappy stores policy intentions separately from platform fields. An intention can be **Require a device passcode**. The catalog maps that intention to an Apple declaration field, an Android policy field, or another platform field.

This design is not limited to handheld Devices. A Device can later describe its type as a tablet, laptop, desktop, server, or another form. Platform adapters can cover Apple systems, Android, Microsoft systems, and Linux systems from vendors such as Red Hat and SUSE.

## Catalog document

The catalog is a versioned JSON document. It contains:

- A Dappy exchange format version.
- A catalog identifier and revision.
- Source name, URL, and source version.
- Stable Dappy setting keys.
- Human-readable labels and descriptions.
- Value types and allowed values.
- Platform targets and value mappings.
- Optional minimum operating system versions.

Dappy includes a small built-in catalog. An administrator can import a replacement on **Policies → Policy catalog**. Dappy validates the document before storage.

Dappy does not fetch and apply a catalog automatically. An unexpected upstream change could alter policy meaning. A future update service should:

1. Read only approved source locations.
2. Convert the source to the Dappy catalog format outside the request path.
3. validate signatures or recorded checksums.
4. Show additions, changes, removals, and deprecated fields.
5. Require administrator approval before activation.
6. Keep the previous catalog revision for rollback and audit work.

Useful upstream sources include Apple's Device Management schema repository and the Android Management API policy reference. Apple declarations are schema-driven JSON objects. Android policies are JSON resources and change over time.

References:

- [Apple Device Management schemas](https://github.com/apple/device-management)
- [Apple declarative management data model](https://developer.apple.com/documentation/devicemanagement/leveraging-the-declarative-management-data-model-to-scale-devices)
- [Android policy resource](https://developers.google.com/android/management/reference/rest/v1/enterprises.policies)
- [Android Management API release notes](https://developers.google.com/android/management/release-notes)

## Policy exchange

A policy export is a JSON document with:

- Format version.
- Catalog identifier.
- Export time.
- Policy identifier, name, root, and assignment.
- Policy revision and state.
- Ordered setting keys and values.

Imports receive a new local policy identifier. The managed root must already exist in the target Dappy installation. Private keys, credentials, device reports, and audit records are never part of a policy export.
