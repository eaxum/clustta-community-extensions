# Clustta Community Extensions

Community-maintained integrations for Clustta's JavaScript extension host.

Each extension owns only the remote service protocol and normalization into the
Clustta integration contract. Credentials, project mappings, permissions, local
files, sync transactions, and DCC safety remain owned by Clustta.

## Extensions

- [AYON](extensions/ayon) - Production workflow with Clustta-backed workfiles
- [Kitsu](extensions/kitsu) - Production tracking for animation and VFX
- [Stairway](extensions/stairway) - Grab-box production tracking for Stairway

See [GitHub Releases](https://github.com/eaxum/clustta-community-extensions/releases) or the [Extension Catalog](https://eaxum.github.io/clustta-community-extensions/registry.json) for current versions.

## Installation

1. Download the desired `<id>-<version>.clx` package from [GitHub Releases](https://github.com/eaxum/clustta-community-extensions/releases).
2. Open Clustta and go to **Settings > Extensions**.
3. Install the `.clx` package and enable the extension.

Packages in this repository are currently unsigned and appear as unverified in Clustta.

## Extension Catalog

Published releases are indexed in a machine-readable JSON catalog containing available extensions, versions, download URLs, and SHA-256 checksums:

- `https://eaxum.github.io/clustta-community-extensions/registry.json`

## Local Development

Run tests:

```text
go test ./...
```

Build `.clx` packages locally into `dist/`:

```text
go run ./tools/build.go
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for contributor guidelines, CLA details, extension requirements, and maintainer release instructions.
