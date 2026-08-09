# Certificate management

## Purpose

Dappy has a certificate boundary for future device enrollment and service certificates. The implementation can create a private key and certificate signing request, send the request to an issuer, and store the returned certificate.

This code does not replace the development certificate script. It is a foundation for later certificate workflows in the application.

## Security boundary

The manager creates the leaf private key locally. It sends only the certificate signing request to the issuer. The issuer returns a certificate and certificate chain.

The first issuer reads a local certificate authority certificate and private key. This mode is for development and controlled local installations. The private key remains in memory only while Dappy runs.

The local repository stores each certificate in a separate directory. It uses these permissions:

- Repository and certificate directories: `0700`.
- Private keys and metadata: `0600`.
- Certificates and chains: `0644`.

Do not store production certificate authority keys in the application filesystem.

## Abstractions

`pki.Manager` coordinates the workflow.

`pki.Issuer` accepts a certificate signing request and returns a signed certificate. `pki.LocalIssuer` is the first implementation.

`pki.Repository` saves and reads certificate records. `pki.FileRepository` is the first implementation.

The manager supports ECDSA P-256 and RSA 3072 leaf keys. It supports server, client, and device identity certificates. The local issuer limits certificate validity and rejects an invalid request signature.

## External certificate service

A future connector implements `pki.Issuer`. It can call a certificate service over HTTPS or another authenticated protocol.

The connector must:

- Authenticate Dappy to the service.
- Send the certificate signing request without the leaf private key.
- Verify the returned certificate and chain.
- Apply timeouts and cancellation.
- Map service errors to Dappy errors.
- Record the external request identifier for audit work.

Some external services can create and hold the leaf private key. That needs a separate key-reference design. Dappy must not pretend that a remote key is exportable. Add this mode only when a selected service requires it.

Revocation and certificate revocation list generation are not implemented yet.

## Inventory

The **Certificates** page lists certificate names, purposes, serial numbers, expiry dates, and renewal state. It does not show private keys. A certificate enters **Renew soon** state 30 days before expiry.

An administrator can mark a certificate as revoked. This state appears in the inventory and audit history. It does not publish a certificate revocation list or notify an external certificate authority. Issuance and renewal actions are not connected to the interface yet.
