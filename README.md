# Clustta Community Extensions

Community-maintained integrations for Clustta's JavaScript extension host.

## Extensions

- `kitsu` - Kitsu production tracking
- `ayon` - AYON production tracking
- `stairway` - Stairway Grab-box production tracking

## Build

```text
go run ./tools/build.go
```

The command validates each manifest and writes installable `.clx` packages to
`dist`. Install a package from Clustta Settings > Extensions. Packages in this
repository are currently unsigned development packages and appear as unverified
inside Clustta.

Each extension owns only the remote service protocol and normalization into the
Clustta integration contract. Credentials, project mappings, permissions, local
files, sync transactions, and DCC safety remain owned by Clustta.
