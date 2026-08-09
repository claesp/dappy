# Mobile device management foundation

## Status

Dappy has a first mobile device management foundation. It does not enroll or control a device yet.

Open a Device and select **Management policy**. The page shows:

- The effective settings for the Device.
- The policy that supplies each setting.
- The directory scope for each setting.
- A simulated Apple translation.
- A simulated Android translation.

The initial baseline policy is stored in the operational database. The platform translations remain previews. They prove the inheritance and translation design before Dappy enrolls a Device.

## Managed directory roots

An organization can have more than one managed directory root. Each policy names its root. A policy applies only to a Device in the same root.

If managed roots overlap, Dappy selects the most specific root. For example, a Device below `ou=Sweden,dc=example,dc=test` uses that root instead of the broader `dc=example,dc=test` root.

This rule prevents policy data from one root from affecting another root.

## Policy order

Dappy applies policies in this order:

1. Managed root.
2. Directory containers, from parent to child.
3. Groups.
4. Person.
5. Device.
6. Temporary exception.

A later value replaces an earlier value with the same setting name. The interface shows the final source.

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

1. Add an operational database and migrations.
2. Store managed roots and policy revisions.
3. Link LDAP entries with `entryUUID` when available.
4. Add policy create, edit, assign, and history pages.
5. Add a capability catalog for each platform and enrollment mode.
6. Create an Apple test service with NanoMDM and SCEP.
7. Select an Android provider or Device Policy Controller approach.
8. Enroll one test device for each selected platform.
