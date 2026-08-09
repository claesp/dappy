# Local TLS certificates

## Purpose

Dappy uses TLS for both network connections:

- Your browser connects to Dappy with HTTPS.
- Dappy connects to a directory server with LDAPS.

The local certificate authority is for development only. Do not use its keys in production.

## Create the certificates

You need OpenSSL. Run this command from the project root:

```sh
make certs
```

The script creates these certificates under `deploy/tls`:

- A root CA certificate that is valid for 10 years.
- An intermediate CA certificate that is valid for 10 years.
- A directory server certificate that is valid for 825 days.
- A Dappy server certificate that is valid for 825 days.

The intermediate CA signs both server certificates. The script includes names for the local containers and `localhost`.

The generated directory is ignored by Git. Keep all private key files private. Anyone who has the root or intermediate private key can create a certificate that your computer trusts.

The script stops if certificates already exist. Use this command only when you intend to replace all local certificates:

```sh
./scripts/generate-dev-certs.sh --force
```

You must install the new root certificate again after replacement.

## Trust the root CA on Windows

Use an Administrator Command Prompt. Replace the path with your project path.

```bat
certutil -addstore Root C:\path\to\dappy\deploy\tls\ca\root-ca.crt
```

Close and reopen your browser after the command completes.

To remove the certificate later, use an Administrator Command Prompt:

```bat
certutil -delstore Root "Dappy Development Root CA"
```

Microsoft documents `certutil` in the [Windows command reference](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/certutil).

## Trust the root CA on macOS

1. Open **Keychain Access**.
2. Select the **System** keychain.
3. Drag `deploy/tls/ca/root-ca.crt` into Keychain Access.
4. Open **Dappy Development Root CA**.
5. Expand **Trust**.
6. Set **When using this certificate** to **Always Trust**.
7. Close the window and enter an administrator password.
8. Close and reopen your browser.

To remove the certificate, select it in the System keychain and press Delete.

Apple describes certificate import in the [Keychain Access guide](https://support.apple.com/en-lamr/guide/keychain-access/kyca2431/mac).

## Trust the root CA on Debian or Ubuntu Linux

Run these commands from the project root:

```sh
sudo cp deploy/tls/ca/root-ca.crt /usr/local/share/ca-certificates/dappy-development-root-ca.crt
sudo update-ca-certificates
```

Close and reopen your browser after the commands complete.

To remove the certificate later:

```sh
sudo rm /usr/local/share/ca-certificates/dappy-development-root-ca.crt
sudo update-ca-certificates --fresh
```

Ubuntu documents this process in the [`update-ca-certificates` manual](https://manpages.ubuntu.com/manpages/questing/man8/update-ca-certificates.8.html).

## Start and verify the services

Start the containers after you create the certificates:

```sh
make container-up
```

Open `https://localhost:8443`. Sign in with user `admin` and password `development-only`.

Verify HTTPS with the project CA file:

```sh
curl --cacert deploy/tls/ca/root-ca.crt https://localhost:8443/healthz
```

Verify the directory server certificate:

```sh
openssl s_client \
  -connect localhost:1636 \
  -servername localhost \
  -CAfile deploy/tls/ca/root-ca.crt \
  -verify_return_error </dev/null
```

The final verification result must be `Verify return code: 0 (ok)`.

## Production note

Create production keys outside this repository. Use a managed certificate authority when one is available. Store keys in a secret service or protected volume. Replace the development administrator password and use a restricted LDAP service account.
