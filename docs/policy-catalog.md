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
- Shared or platform-specific value rules.
- Single-value or list cardinality.
- Defined platforms and their display names.
- Platform targets and value mappings.
- Optional minimum operating system versions.

Dappy includes a small built-in catalog. An administrator can import a replacement on **Policies → Policy catalog**. Dappy validates the document before storage.

## Catalog administration

Use **Policies → Policy catalog** to manage the active catalog. You can:

- Add, edit, and delete a platform.
- Add, edit, and delete a setting.
- Map a setting to any defined platform.
- Define allowed values and provider value conversions.
- Set an optional minimum operating system version for each mapping.

Platform names and setting names are stable identifiers. You cannot rename them after creation. Change the display name when the text shown to administrators must change. This rule prevents a rename from breaking stored policies or imported documents.

You cannot delete a platform while a setting still maps to it. Remove those mappings first. You can delete a setting while older policy revisions still refer to it. Those revisions keep their stored values, but translation reports that the definition is not present in the active catalog.

Each change creates a new catalog revision. Dappy records the administrator action in the audit history.

Each Policy page reads its platform tabs from the active catalog. Select a tab to view that platform's translated fields. The server renders the selected platform, so this interface does not need JavaScript. A newly defined platform appears automatically.

## Setting values

A setting has one value type:

- True or false.
- Text.
- Whole number.
- Decimal number.
- Version.
- Application identifier.
- Web address.
- Date.
- Date and time.
- Duration.

Dappy shows a control that matches the value type. For example, a true-or-false setting uses a selection control. Dates use a date field. Numbers, web addresses, versions, application identifiers, date-times, and durations have server-side validation. Duration values use Go duration syntax, such as `30m` or `24h`.

Cardinality is separate from the value type. Select **Allow multiple values** to make a list of any value type. Policy forms then accept one item per line. The JSON policy format stores list items as an ordered array. Platform translation emits one mapped target for each item.

Allowed values are optional. When they exist, every policy value must match one of them. A value mapping can convert each shared value to the value required by one platform.

A setting also has one value rule:

- **Shared value** uses the same source value on every mapped platform.
- **Shared value with platform overrides** uses a shared fallback and permits a different value for a platform.
- **Value required for each platform** requires a value for every mapped platform.

For example, **Minimum operating system version** remains one logical setting. Its Apple value can be `17`, while its Android value can be `12`. The catalog mapping selects the target field. The policy revision stores the source value for each platform. This separation permits catalog mappings to change without changing the administrator's policy values.

Use the Settings table on a Policy page to add, edit, or delete a value. Each change creates a new immutable Policy revision. A new revision inherits all settings from the previous revision before it applies the requested change. The setting picker has search and pagination for large catalogs.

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
- Shared and platform-specific value variants.

Imports receive a new local policy identifier. The managed root must already exist in the target Dappy installation. Private keys, credentials, device reports, and audit records are never part of a policy export.
