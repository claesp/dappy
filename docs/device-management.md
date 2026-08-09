# Device management foundation

## Status

Dappy has a first device management foundation. It does not enroll or control a Device yet.

Open a Device and select **Management policy**. The page shows:

- The effective settings for the Device.
- The policy that supplies each setting.
- The directory scope for each setting.
- An Apple translation preview.
- An Android translation preview.

The initial baseline policy is stored in the operational database. The platform translations remain previews. They prove the inheritance and translation design before Dappy enrolls a Device.

Dappy now provides policy create, revision, assignment, import, and export pages. A versioned policy catalog maps generic intentions to platform fields. See [Policy catalog and exchange format](policy-catalog.md).

Policy settings can contain one value or an ordered list. The policy catalog defines the value type, cardinality, and platform value rule. Administrators manage settings in a separate table on each Policy page. Each add, edit, or delete action creates an immutable revision that inherits the other settings.

A value can be shared, optionally replaced for one platform, or required for every mapped platform. For example, one minimum-version setting can use `17` for Apple and `12` for Android. Each platform adapter receives the value selected for that platform.

The Device model is not limited to one form. Future Device metadata can identify tablets, laptops, desktops, servers, and other types. The same policy resolver can support Microsoft, Apple, and Linux computer management adapters after their capability catalogs exist.

The Device Policy page reads its platform preview tabs from the active catalog. It shows all platforms until Dappy can identify the Device platform. The server-side view can then restrict the page to the matching platform without changing the template.

The local Podman stack seeds Policies that exercise multiple roots, hierarchy inheritance, platform values, lists, and Person-over-Device priority. The first generated Person owns the first generated Device and supplies the final screenshot setting for that Device.

## Managed directory roots

An organization can have more than one managed directory root. Each policy names its root. A policy applies only to a Device in the same root.

If managed roots overlap, Dappy selects the most specific root. For example, a Device below `ou=Sweden,dc=example,dc=test` uses that root instead of the broader `dc=example,dc=test` root.

This rule prevents policy data from one root from affecting another root.

## Policy order

Dappy applies policies in this order:

1. Managed root.
2. Directory containers, from parent to child.
3. Groups.
4. Device.
5. Person who owns the Device.
6. Temporary exception.

A later value replaces an earlier value with the same setting name. A platform-only value replaces that platform and keeps inherited values for other platforms. A shared value replaces the complete lower-priority setting. A Person policy therefore has higher priority than a Device policy. Settings that are not present in the Person policy still come from the Device, group, container, or managed root. A Device without an owner does not match a Person policy. The interface shows the final source.

This order makes policy follow a Person when that Person changes Devices. The directory `owner` attribute links each Device to its Person entry.

## Data boundary

LDAP remains the source for People, Devices, ownership, groups, and directory structure.

Operational management data uses a separate SQLite database in this iteration. This data includes:

- Policies and revisions.
- Enrollment state.
- Push tokens.
- Pending commands.
- Device reports.
- Audit records.
- Provider credentials.

Use a stable directory entry identifier, such as `entryUUID`, to link operational data to LDAP. Do not use only a distinguished name. A move in the directory changes the distinguished name.

See [Operational database](operational-database.md).

## Platform boundary

Apple and Android use separate adapters. A shared policy expresses an intention, such as **Require a device passcode**. Each adapter translates that intention to its platform format.

Platform-only settings are also permitted. The capability check must report when a platform cannot apply a setting.

### Apple

The proposed Apple adapter uses the Apple device management protocol and Declarative Device Management. Evaluate NanoMDM as a separate service before Dappy adds a Go dependency.

Apple device management needs a public TLS service, device identity certificates, an Apple Push Notification service certificate, and enrollment profiles. Organization-owned automatic enrollment also needs Apple Business Manager.

References:

- [Apple Device Management](https://developer.apple.com/documentation/devicemanagement/)
- [Apple Declarative Device Management](https://developer.apple.com/documentation/devicemanagement/declarative-management)
- [NanoMDM](https://github.com/micromdm/nanomdm)

### Android

Dappy is for internal use. Google does not permit an internal-only solution to use the Android Management API as its production management service.

The Android adapter must therefore use one of these options:

- Connect to an approved external Android management provider.
- Use a separate Device Policy Controller that the organization operates and maintains.

The current Android adapter is a simulation only.

References:

- [Android Management API permissible use](https://developers.google.com/android/management/permissible-usage)
- [Android device management overview](https://source.android.com/docs/devices/admin)

## Next implementation steps

1. Add enrollment state and command storage.
2. Create an Apple test service with NanoMDM and SCEP.
3. Select an Android provider or Device Policy Controller approach.
4. Enroll one test Device for each selected platform.
5. Add reviewed capability catalogs for Microsoft, Apple computer, and selected Linux systems.
