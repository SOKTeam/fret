# Releasing

Releases are made from `main` by pushing a `v*` tag. The binaries wait in a **draft** release until a
maintainer publishes it on GitHub; the Docker image, however, is pushed to the registry as soon as the
tag's build succeeds. Tag only what is ready.

## Checklist

1. `make test lint` passes, and CI is green on `main`.
2. `CHANGELOG.md`: the section of the version gets its date, `## [x.y.z] - YYYY-MM-DD`.
3. The documentation describes the release; screenshots in `docs/screenshots/` show the current
   interface.
4. Tag and push:

```sh
git tag v1.0.0
git push origin v1.0.0
```

## What the tag triggers

`.github/workflows/release.yml` runs only on a `v*` tag:

1. **CI** again (Go, interface, Docker build).
2. **Binaries** with GoReleaser (`.goreleaser.yaml`): Linux only, amd64 and arm64,
   archived with the license, the changelog and `compose.yaml`, plus `checksums.txt`. The GitHub
   release is created as a **draft**. macOS and Windows get no binary: Docker serves them, and the code
   still builds there from source (`make build`).
3. **Docker image** `ghcr.io/laidwin/fret` for `linux/amd64` and `linux/arm64`, tagged `1.0.0`, `1.0`
   and `latest` (`latest` is skipped for pre-releases such as `v1.1.0-rc.1`).

Then, on GitHub, review the draft release, paste the changelog section into its notes, and click
**Publish release**.

## Versions

Fret follows [semantic versioning](https://semver.org/):

- **patch** (`1.0.1`): fixes only;
- **minor** (`1.1.0`): new features, compatible with existing setups and scripts;
- **major** (`2.0.0`): a change that needs action from users (configuration, API), described in the
  changelog.

The version is set at build time (`-X main.version=…`); `fret version` prints it.

## The documentation site

`.github/workflows/docs.yml` builds this site with Kiln's reusable workflow and publishes it on GitHub
Pages at every push to `main` that changes the documentation. The repository must have **Settings ›
Pages › Source** set to **GitHub Actions**.
