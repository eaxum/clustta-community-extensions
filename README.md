# Clustta Community Extensions

Community-maintained integrations for Clustta's JavaScript extension host.

Each extension owns only the remote service protocol and normalization into the
Clustta integration contract. Credentials, project mappings, permissions, local
files, sync transactions, and DCC safety remain owned by Clustta.

## Extensions

| Extension | ID | Version | Min Clustta | Auth Type | Release |
| --- | --- | --- | --- | --- | --- |
| [AYON](extensions/ayon) | `ayon` | `1.0.0` | `0.4.43` | `token` | [Releases](https://github.com/eaxum/clustta-community-extensions/releases?q=ayon-) |
| [Kitsu](extensions/kitsu) | `kitsu` | `1.0.0` | `0.4.43` | `password` | [Releases](https://github.com/eaxum/clustta-community-extensions/releases?q=kitsu-) |
| [Stairway](extensions/stairway) | `stairway` | `1.4.0` | `0.4.43` | `oidc` | [Releases](https://github.com/eaxum/clustta-community-extensions/releases?q=stairway-) |

## Installation

1. Download the desired `<id>-<version>.clx` archive from the [GitHub Releases](https://github.com/eaxum/clustta-community-extensions/releases) page.
2. Open Clustta and go to **Settings > Extensions**.
3. Install the downloaded `.clx` file and enable the extension.

Packages in this repository are currently unsigned development packages and appear as unverified inside Clustta until signed registry verification is enabled.

## Extension Catalog / Registry

Clustta Desktop can discover available extensions, versions, download URLs, and SHA-256 digests from the published catalog:

- **Catalog URL:** `https://eaxum.github.io/clustta-community-extensions/registry.json`

The catalog follows the [RFC 038 Signed Extension Registry](https://github.com/eaxum/clustta-features) document layout (`schemaVersion: 1`) so it works as an unsigned catalog immediately and remains forward-compatible once signed envelopes are added:

- Each version entry records `version`, `minimumClusttaVersion`, `downloadUrl`, `packageSha256`, `contentSha256`, `publishedAt`, and `status` (`active`, `deprecated`, or `revoked`, with optional `reason` and `replacementVersion`).
- **`packageSha256`**: lowercase hex SHA-256 of the deterministic `.clx` zip archive.
- **`contentSha256`**: lowercase hex SHA-256 computed over sorted relative slash-paths inside the package; for each file, `<relative_path>\n<hex(sha256(file_bytes))>\n` is fed in order into an outer SHA-256 hasher.

## Local Development

Run all contract and build tests:

```text
go test -v ./...
```

Build all extensions into `dist/`:

```text
go run ./tools/build.go
```

Build a single extension with its `.metadata.json` sidecar:

```text
go run ./tools/build.go -extension stairway -out dist -metadata
```

Generate a local development `registry.json` alongside all packages:

```text
go run ./tools/build.go -out dist -metadata -overrides registry/overrides.json -registry dist/registry.json
```

## Releases & Automation

Extensions are versioned independently in their own `extensions/<id>/manifest.json` and released with per-extension tags in `<id>-<version>` format (for example, `ayon-1.0.0`, `kitsu-1.0.0`, `stairway-1.4.0`):

- **`.github/workflows/ci.yml`** - Runs `go test -v ./...` and validates building packages + `registry.json` on pushes to `main` and pull requests.
- **`.github/workflows/cla.yml`** - Enforces the Eaxum Contributor License Agreement on pull requests.
- **`.github/workflows/release-extension.yml`** - Triggered on `<id>-<version>` tag pushes (or `workflow_dispatch`), validates the tag against `extensions/<id>/manifest.json`, builds `<id>-<version>.clx`, `<id>-<version>.metadata.json`, and `SHA256SUMS.txt`, creates the GitHub Release (`--latest=false`), and triggers registry publishing.
- **`.github/workflows/publish-registry.yml`** - Aggregates `*.metadata.json` assets from all non-draft, non-prerelease GitHub Releases, applies `registry/overrides.json`, and deploys `registry.json` to GitHub Pages.

### Repository Setup Requirements

- **GitHub Pages**: Enable in **Settings > Pages** with **Source: GitHub Actions**.
- **CLA Assistant**: Ensure the `PERSONAL_ACCESS_TOKEN` repository or organization secret is configured for writing signatures to `eaxum/cla-signatures`.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for contributor guidelines, CLA details, manifest requirements, and maintainer release instructions.
