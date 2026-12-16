# Stairway integration contract

## Status

The Stairway extension targets the supplied external API contract at `/external/v1`. It uses OIDC Authorization Code with PKCE and maps Stairway projects, entities, task types, and tasks into Clustta's existing integration models. Scenes are used only when a task has no entity parent.

Status mapping is intentionally deferred. Stairway statuses describe a constrained task lifecycle, while Clustta statuses are project-defined workflow labels. The extension does not declare status capabilities, returns no external statuses, and rejects status update requests as unsupported.

## Authentication

- Live API and issuer: `https://api.projectstairway.net`
- Development API and issuer: `https://dev-api.projectstairway.net`
- Client: `clustta-desktop`
- Flow: OIDC Authorization Code with PKCE
- Validation: `GET /oauth/userinfo`
- Scopes: `openid profile catalog:read tasks:read tasks:write comments:write files:write`
- Live resource: `https://api.projectstairway.net/external`
- Development resource: `https://dev-api.projectstairway.net/external`

Clustta stores the access token in its credential store. Refresh tokens can be enabled later when the registered Stairway client permits the `offline_access` scope.

## Mapping

| Stairway | Clustta | Notes |
| --- | --- | --- |
| Project | External project | Task counts are shown as project statistics. |
| Scene | Collection | Included only for tasks without `entityId`. `scene.title` is used when present, otherwise `SC###`. |
| Entity | Collection | Entity hierarchy is preserved with `entity.parentId`. Asset-like entity types share the `asset` directory scope. |
| Task type | Asset type | Task type IDs remain stable mapping keys. |
| Task | Asset | `task.entityId` is preferred as the parent, with `task.sceneId` as the fallback. |
| Assignee | Asset assignees | Stairway's optional single assignee becomes a zero-or-one item list. |
| Department, difficulty, version, transitions | Asset metadata | Preserved for sync and diagnostics. |
| Status | Status string only | Read and write mapping UI is disabled by returning no statuses. |

The API declares stable scene and entity IDs. Entities are the canonical hierarchy. Every task must reference an entity or scene collection; scene display names have a deterministic fallback.

## Default directory mapping

The `3d-production` preset uses kebab-case names and maps production subjects separately from their tasks:

| Scope | Template |
| --- | --- |
| Asset | `Assets/<CollectionType>/<Asset>/<OutputName><TemplateExtension>` |
| Sequence | `Sequences/<Sequence>/<OutputName><TemplateExtension>` |
| Shot | `Shots/<Sequence>/<Shot>/<OutputName><TemplateExtension>` |
| Scene fallback | `Scenes/<Scene>/<OutputName><TemplateExtension>` |

Characters, props, environments, and other non-hierarchy entity types use the asset scope while retaining their Stairway type as the Clustta collection type.

## Endpoints used

| Method and path | Use |
| --- | --- |
| `GET /projects` | List accessible projects. |
| `GET /scenes?projectId={projectId}` | Build scene collections. |
| `GET /projects/{projectId}/entities` | Build generic entity collections. |
| `GET /entity-types` | Build Clustta collection type choices. |
| `GET /task-types` | Build Clustta asset type choices. |
| `GET /tasks?projectId={projectId}` | Build task assets. |
| `POST /uploads` | Create a presigned preview upload. |
| `PUT {presignedUrl}` | Upload preview bytes without OIDC credentials. |
| `POST /uploads/{uploadId}/complete` | Complete verification and scanning. |
| `GET /uploads/{uploadId}` | Fallback polling when completion is not yet final. |
| `POST /tasks/{taskId}/previews` | Attach the ready upload and optional comment. |

List endpoints use cursor pagination with a limit of 100. The extension caps pagination and upload polling to prevent an unbounded host invocation.

## Preview behavior

Clustta passes the checkpoint ID, local file size, path, and optional comment to the extension. The checkpoint ID supplies deterministic idempotency keys for upload creation and preview attachment. Supported formats match Stairway's contract: PNG, JPEG, WebP, GIF, MP4, WebM, QuickTime, and PDF.

The extension host only permits the exact presigned URL returned by an already allowed Stairway response. It omits the OIDC authorization header from the object-storage upload.

## Deferred status work

Before enabling status mappings, define an explicit policy for:

- mapping project-defined Clustta statuses to Stairway's fixed lifecycle;
- validating each task's `allowedTransitions`;
- collecting assignee, review scope, note, and preview prerequisites;
- handling `If-Match`, idempotency, and transition conflicts;
- deciding whether checkpoint upload and status transition form one user operation.

Until then, checkpoint previews and comments work independently of status changes.
