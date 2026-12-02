# Stairway integration contract

## Status

This document proposes the production data contract needed to connect Stairway to Clustta. The dashboard screenshot is the source for task concepts. Existing Stairway client code in the related client branch confirms the host, bearer token, version prefix, and response envelope, but it does not expose production task endpoints.

The production endpoint names and payloads below are therefore a proposed contract, not a description of an existing Stairway API.

## Confirmed Stairway conventions

- Production app URL: `https://app.projectstairway.net`
- Development app URL: `https://dev-app.projectstairway.net`
- API prefix: `/api/v1`
- Authentication: `Authorization: Bearer <stairway_token>`
- Client identification: `Clustta-Agent: <versioned user agent>`
- Success envelope: `{ "data": ... }`
- Errors may contain `detail`, `message`, or `title`
- Existing session endpoint: `DELETE /api/v1/auth/session`
- Existing Clustta roster endpoint: `GET /api/v1/clustta/roster`

## Dashboard model

The screenshot supports the following domain model:

| Dashboard concept | Proposed Stairway entity | Clustta integration entity |
| --- | --- | --- |
| Grab-box | Project | `ExternalProject` |
| Scene filter | Scene | `ExternalCollection` |
| Task row or card | Task | `ExternalAsset` |
| Department tabs | Department | Task metadata and filter |
| Task type filter | Task type | `ExternalTypeInfo` |
| Status filter | Task status | `ExternalStatusInfo` |
| Difficulty filter | Difficulty | Task metadata |
| Rules | Project workflow rules | Not imported in the first version |

For the first version, only scenes and tasks should be synchronized. Departments, difficulty, and rules should not create artificial Clustta folders.

## Proposed Stairway resources

### Project

```json
{
  "id": "project_grab_box",
  "name": "Grab-box",
  "description": "Animated short production",
  "status": "active",
  "createdAt": "2026-11-03T10:15:00Z",
  "updatedAt": "2026-12-02T08:30:00Z"
}
```

### Department

```json
{
  "id": "department_animation",
  "name": "Animation",
  "slug": "animation",
  "position": 10,
  "color": "#7C8CF8"
}
```

The visible dashboard suggests at least `Animation`, `Art and Writing`, `Assets`, `Lighting and VFX`, and `Post-Production`.

### Scene

```json
{
  "id": "scene_010",
  "projectId": "project_grab_box",
  "parentId": null,
  "name": "SC010",
  "description": "Opening scene",
  "position": 10,
  "metadata": {
    "frameStart": 1001,
    "frameEnd": 1120
  },
  "createdAt": "2026-11-04T09:00:00Z",
  "updatedAt": "2026-12-01T17:42:00Z"
}
```

`parentId` allows Stairway to add an episode or sequence hierarchy later without changing the contract.

### Task type

```json
{
  "id": "task_type_character_animation",
  "departmentId": "department_animation",
  "name": "Character Animation",
  "slug": "character-animation",
  "active": true
}
```

### Task status

```json
{
  "id": "status_in_progress",
  "name": "In Progress",
  "shortName": "WIP",
  "color": "#5B8DEF",
  "position": 20,
  "terminal": false
}
```

### Difficulty

```json
{
  "id": "difficulty_medium",
  "name": "Medium",
  "position": 20,
  "color": "#F2B84B"
}
```

### Task

```json
{
  "id": "task_01JG8M8R5YQZ",
  "projectId": "project_grab_box",
  "sceneId": "scene_010",
  "departmentId": "department_animation",
  "taskTypeId": "task_type_character_animation",
  "statusId": "status_in_progress",
  "difficultyId": "difficulty_medium",
  "name": "Animate hero entrance",
  "description": "Block and polish the entrance performance",
  "assignees": [
    {
      "id": "user_123",
      "name": "Ada Artist",
      "email": "ada@example.com"
    }
  ],
  "dueDate": "2026-12-18",
  "version": 4,
  "createdAt": "2026-11-12T14:20:00Z",
  "updatedAt": "2026-12-02T08:30:00Z"
}
```

## Proposed read endpoints

All list endpoints should support cursor pagination and return an empty `items` array rather than `null`.

```json
{
  "data": {
    "items": [],
    "page": {
      "nextCursor": null,
      "hasMore": false
    }
  }
}
```

| Method and path | Purpose | Required by Clustta operation |
| --- | --- | --- |
| `GET /api/v1/auth/me` | Validate the bearer token and return the current user | Authenticate and validate token |
| `GET /api/v1/projects?status=active` | List accessible projects | Link a project |
| `GET /api/v1/projects/{projectId}` | Read one project | Validate a saved link |
| `GET /api/v1/projects/{projectId}/departments` | List dashboard departments | Preserve task metadata and filtering |
| `GET /api/v1/projects/{projectId}/scenes` | List project scenes | Build Clustta collections |
| `GET /api/v1/projects/{projectId}/task-types` | List task types used by the project | Configure Clustta asset type mappings |
| `GET /api/v1/projects/{projectId}/task-statuses` | List allowed task statuses | Configure status mappings |
| `GET /api/v1/projects/{projectId}/difficulties` | List difficulty values | Preserve task metadata |
| `GET /api/v1/projects/{projectId}/tasks` | List project tasks | Build Clustta assets |
| `GET /api/v1/projects/{projectId}/tasks/{taskId}` | Read current task state | Preserve status during preview upload |

The task list should accept the dashboard filters without requiring Clustta to use them during a full synchronization:

```text
GET /api/v1/projects/{projectId}/tasks
  ?departmentId=department_animation
  &taskTypeId=task_type_character_animation
  &statusId=status_in_progress
  &difficultyId=difficulty_medium
  &sceneId=scene_010
  &updatedAfter=2026-12-01T00:00:00Z
  &cursor=opaque_cursor
  &limit=200
```

`updatedAfter` is not required for the first version, but it gives the integration a safe incremental synchronization path later.

## Proposed write endpoints

### Update task status

```text
PATCH /api/v1/projects/{projectId}/tasks/{taskId}
Idempotency-Key: <uuid>
Content-Type: application/json
```

```json
{
  "statusId": "status_review"
}
```

Response:

```json
{
  "data": {
    "id": "task_01JG8M8R5YQZ",
    "statusId": "status_review",
    "updatedAt": "2026-12-02T09:10:00Z"
  }
}
```

The server should reject statuses that are not allowed by the project's rules with a `409` response and an actionable `detail` message.

### Submit a checkpoint preview

Clustta's existing integration contract treats the comment, optional status transition, and file as one operation. Stairway should expose the same semantic operation rather than forcing clients to coordinate several partially successful requests.

```text
POST /api/v1/projects/{projectId}/tasks/{taskId}/submissions
Idempotency-Key: <checkpoint-id>
Content-Type: multipart/form-data
```

Multipart fields:

| Field | Type | Required |
| --- | --- | --- |
| `file` | Binary | Yes |
| `comment` | String | No |
| `statusId` | String | No |
| `checkpointId` | String | Yes |
| `fileName` | String | Yes |
| `contentType` | String | Yes |

Response:

```json
{
  "data": {
    "id": "submission_01JG8Q4Y4W9P",
    "taskId": "task_01JG8M8R5YQZ",
    "checkpointId": "clustta_checkpoint_id",
    "comment": "Ready for review",
    "statusId": "status_review",
    "preview": {
      "id": "preview_01JG8Q5AGQJ3",
      "fileName": "SC010_animation_v004.mp4",
      "contentType": "video/mp4",
      "size": 18432000,
      "url": "https://signed.example/preview"
    },
    "createdAt": "2026-12-02T09:15:00Z"
  }
}
```

For large files, the same resource can later use a create-upload-complete flow. It is not needed for the first implementation unless the Stairway proxy has a restrictive upload limit.

## Optional webhooks

Webhooks are not required for the first version. Polling during an explicit user sync is enough. If Stairway later needs near real-time updates, these event types cover the integration:

- `scene.created`
- `scene.updated`
- `scene.deleted`
- `task.created`
- `task.updated`
- `task.deleted`
- `task.status_changed`

Webhook delivery should be signed, retryable, ordered per project where practical, and contain stable event IDs for deduplication.

## Clustta adapter mapping

| Stairway field | Clustta field |
| --- | --- |
| `project.id` | `ExternalProject.ID` |
| `project.name` | `ExternalProject.Name` |
| `scene.id` | `ExternalCollection.ID` |
| `scene.parentId` | `ExternalCollection.ParentID` |
| `scene.name` | `ExternalCollection.Name` |
| `scene.metadata` | `ExternalCollection.Metadata` |
| `task.id` | `ExternalAsset.ID` |
| `task.sceneId` | `ExternalAsset.ParentID` |
| `task.name` | `ExternalAsset.Name` |
| `task.statusId` | `ExternalAsset.Status` |
| `task.assignees[].id` | `ExternalAsset.Assignees` |
| `task.dueDate` | `ExternalAsset.DueDate` |
| `taskType.name` | `ExternalAsset.AssetType` |
| `task.taskTypeId` | `ExternalAsset.AssetTypeID` |
| `task.description` | `ExternalAsset.Description` |
| department and difficulty IDs | Proposed `ExternalAsset.Metadata` |

The current `ExternalAsset` model has no metadata field even though integration asset mappings already have `external_metadata`. Add this field before implementing Stairway so department, difficulty, and source version are not discarded:

```go
Metadata map[string]interface{} `json:"metadata,omitempty"`
```

Suggested metadata payload:

```json
{
  "department_id": "department_animation",
  "difficulty_id": "difficulty_medium",
  "source_version": 4,
  "updated_at": "2026-12-02T08:30:00Z"
}
```

## Kitsu equivalence

| Clustta operation | Existing Kitsu call | Proposed Stairway call |
| --- | --- | --- |
| Authenticate | `POST /api/auth/login` | Existing Stairway Discord SSO token, then `GET /api/v1/auth/me` |
| Validate token | `GET /api/auth/authenticated` | `GET /api/v1/auth/me` |
| List projects | `GET /api/data/projects` | `GET /api/v1/projects` |
| List hierarchy | Episodes, sequences, shots, edits, and assets endpoints | `GET /api/v1/projects/{projectId}/scenes` |
| List tasks | `GET /api/data/projects/{projectId}/tasks` | `GET /api/v1/projects/{projectId}/tasks` |
| List task types | `GET /api/data/task-types` plus project task filtering | `GET /api/v1/projects/{projectId}/task-types` |
| List statuses | `GET /api/data/task-status` | `GET /api/v1/projects/{projectId}/task-statuses` |
| Update status | `POST /api/actions/tasks/{taskId}/comment` | `PATCH /api/v1/projects/{projectId}/tasks/{taskId}` |
| Upload preview | Create comment, create preview slot, upload file | `POST /api/v1/projects/{projectId}/tasks/{taskId}/submissions` |

## Implementation sequence

1. Add the proposed production endpoints and handler tests to Stairway.
2. Add `Metadata` to `ExternalAsset` and carry it into `IntegrationAssetMapping.ExternalMetadata`.
3. Finalize the Stairway `.clx` extension with OIDC authentication and cursor pagination.
4. Add extension contract tests for response envelopes, pagination, mapping, status updates, and multipart submissions.
5. Enable the extension only after `auth/me`, project, scene, task, type, status, and submission endpoints are available.
6. Reuse the existing integration link, type mapping, status mapping, sync preview, and checkpoint push UI.

## Decisions still required

- Confirm whether a task can exist without a scene. If yes, Stairway should expose a stable project-level collection for unscoped tasks.
- Confirm whether Stairway uses scenes only or also episodes and sequences.
- Confirm whether Discord SSO tokens are valid for production data or whether Stairway should issue a separate scoped integration token.
- Confirm maximum preview size and accepted media types.
- Confirm whether task rules allow direct status transitions or require a submission for some transitions.
- Confirm whether deleted scenes and tasks are returned as tombstones for incremental sync.
