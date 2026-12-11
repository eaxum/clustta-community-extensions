# Contributing to Clustta Community Extensions

Thank you for helping grow Clustta's ecosystem of production tracking and studio integrations.

## Contributor License Agreement (CLA)

All pull requests require signing the [Eaxum Contributor License Agreement](https://github.com/eaxum/.github/blob/main/CLA.md) before they can be merged.

- On your first pull request, the CLA bot will comment with a link to the agreement.
- Reply on the pull request with:

  ```text
  I have read the CLA Document and I hereby sign the CLA
  ```

- Your signature is stored once in `eaxum/cla-signatures` and applies automatically across all Eaxum repositories.

## Adding or Updating an Extension

### Directory Layout

Each extension lives in its own folder under `extensions/<id>/`:

```text
extensions/<id>/
  manifest.json
  main.js
  assets/
    icon.svg        # optional
```

### Manifest Requirements (`manifest.json`)

Every extension manifest must declare:

- `schemaVersion`: `1`
- `id`: lowercase identifier matching the folder name under `extensions/` (`^[a-z0-9]+(?:[.-][a-z0-9]+)*$`)
- `name`: human-readable display name
- `version`: SemVer string (`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?$`)
- `minimumClusttaVersion`: minimum compatible Clustta Desktop version
- `entrypoint`: JavaScript entry file relative to the extension root (typically `"main.js"`)
- `integrationApiVersion`: `1`
- `capabilities`: declared integration capabilities (such as `projects.read`, `hierarchy.read`, `tasks.read`, `types.read`, `statuses.read`, `task.status.write`, `task.comment.write`, `preview.upload`, `entity-url.read`, `workfiles`)
- `networkHosts`: explicit allowed hosts (for example `["$apiUrl"]`)
- `authentication`: core-owned authentication spec (`token`, `password`, `oidc`, or `none`)
- `mapping`: default directory mapping preset, templates, placeholders, and mapping capability flags

### Integration Contract (`main.js`)

The entrypoint runs inside Clustta's `goja` JavaScript host and must register its handlers via `clustta.register({...})`.

Required handlers verified by `contract/contract_test.go`:

- `getProjects`
- `getProjectCollections`
- `getProjectAssets`
- `getCollectionTypes`
- `getAssetTypes`
- `getTaskStatuses`
- `updateAssetStatus`
- `uploadPreview`

Optional handlers:

- `getExternalEntityURL` (when `entity-url.read` capability is declared)

`getProjectCollections` must keep directory scope separate from provider classification:

- `type`: external collection type used for Clustta type mapping, such as `Character` or `Shot`
- `entity_type`: provider-neutral directory scope, such as `asset`, `shot`, `edit`, or `scene`

Every task returned by `getProjectAssets` must reference a collection ID returned by `getProjectCollections`.

### Security Rules

- Never embed API keys, client secrets, passwords, or private tokens in manifests or scripts.
- Never bundle native binaries or executable code outside the JavaScript contract.
- Keep all outbound requests scoped to declared `networkHosts`.
- Keep local filesystem access, credential storage, sync transactions, and DCC safety in Clustta rather than inside extension scripts.

## Testing & Pull Request Checklist

Before opening a pull request:

1. Run the full test suite:

   ```text
   go test -v ./...
   ```

2. Add or update contract tests in `contract/contract_test.go` covering your extension's manifest metadata, required handlers, and payload mapping using mocked `clustta.http` responses.
3. Verify deterministic packaging and metadata generation:

   ```text
   go run ./tools/build.go -out dist -metadata -overrides registry/overrides.json -registry dist/registry.json
   ```

4. Bump `version` in `extensions/<id>/manifest.json` whenever changing an already-released extension.
5. Do not commit generated `.clx`, `.metadata.json`, or `dist/` build artifacts.

## Maintainer Release Guide

### Publishing an Extension Release

Each extension is released independently with a tag matching `<id>-<version>`:

1. Ensure the `version` bump in `extensions/<id>/manifest.json` is merged to `main`.
2. Create and push the release tag (or run **Actions > Release Extension** via `workflow_dispatch`):

   ```text
   git tag <id>-<version>
   git push origin <id>-<version>
   ```

   For example:

   ```text
   git tag stairway-1.4.0
   git push origin stairway-1.4.0
   ```

3. The `Release Extension` workflow validates the tag against `manifest.json`, runs `go test -v ./...`, builds `<id>-<version>.clx`, `<id>-<version>.metadata.json`, and `SHA256SUMS.txt`, creates the GitHub Release, and triggers `Publish Extension Registry` to update `registry.json` on GitHub Pages.

### Deprecating or Revoking a Version

To mark an existing released version as `deprecated` or `revoked` without modifying release assets:

1. Open a pull request updating `registry/overrides.json`:

   ```json
   {
     "versions": [
       {
         "id": "stairway",
         "version": "1.2.0",
         "status": "revoked",
         "reason": "Describe why this version should no longer be used",
         "replacementVersion": "1.4.0"
       }
     ]
   }
   ```

2. Once merged to `main`, `Publish Extension Registry` automatically rebuilds and publishes the updated `registry.json`.
