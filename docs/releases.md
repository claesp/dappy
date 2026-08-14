# Release and container image

Dappy uses Semantic Versioning. A release tag has the format `vMAJOR.MINOR.PATCH`.

- Increase `MAJOR` for an incompatible change.
- Increase `MINOR` for a compatible feature.
- Increase `PATCH` for a compatible fix.

The project is in early development. Use `v0.MINOR.PATCH` until the interfaces are stable.

## Create a release

First, make sure that the `main` branch contains the release commit. Run all checks. Then create and push an annotated tag:

```sh
make check
git tag -a v0.1.0 -m "Dappy v0.1.0"
git push origin v0.1.0
```

The GitHub Actions workflow validates the tag. It builds one image index for these platforms:

- `linux/amd64`
- `linux/arm64`

The workflow publishes the image to `ghcr.io/claesp/dappy`. A `v0.1.0` release creates these image tags:

- `v0.1.0`
- `0.1.0`
- `0.1`
- `0`
- `latest`
- A tag for the Git commit

The `latest` tag identifies the most recent stable release. A build from the default branch uses the `edge` tag. A pull request builds both platforms but does not publish an image.

The exact Git tag is the primary image tag and the version that Dappy reports. For example, Git tag `v0.1.0` produces image `ghcr.io/claesp/dappy:v0.1.0`.

After the container image succeeds, the workflow builds these static Linux release archives:

- `dappy_0.1.0_linux_amd64.tar.gz`
- `dappy_0.1.0_linux_aarch64.tar.gz`

Each archive contains the Dappy binary, the README, and the license. The AArch64 binary uses the Go `arm64` target. The workflow also creates `checksums.txt` with a SHA-256 checksum for each archive.

The workflow creates a GitHub Release for the same Git tag. GitHub generates the release notes. The two binary archives and checksum file are release assets. The release is created only after source verification and the multi-platform container build succeed.

GitHub creates the container package when the workflow publishes the first image. Set the package visibility to public in the package settings if anonymous users must pull it.

## Pull an image

```sh
podman pull ghcr.io/claesp/dappy:v0.1.0
```

The image includes its version, source revision, and build time as standard Open Container Initiative labels. The Dappy startup log also reports the version.

## Image design

The build stage uses the official Go Alpine image. The runtime stage uses the official Alpine image. The runtime contains only Dappy, BusyBox tools, and `su-exec`. Dappy runs as the unprivileged `dappy` user after the entry point prepares its data and certificate folders.

The build does not use CGo. This permits the same source build for AMD64 and ARM64 without native system libraries.

Dependabot checks the GitHub Actions and container base images each week. Review and test each proposed update before merge.
