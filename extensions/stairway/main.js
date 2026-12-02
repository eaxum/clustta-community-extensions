(function () {
  var API_PREFIX = "/api/v1";
  var PAGE_LIMIT = 200;
  var STAIRWAY_AGENT = "clustta-stairway-extension/1.0.0";

  function request(method, path, body, headers) {
    var requestHeaders = headers || {};
    requestHeaders["Clustta-Agent"] = STAIRWAY_AGENT;
    return clustta.http({
      method: method,
      path: path,
      body: body,
      headers: requestHeaders
    }).body;
  }

  function data(payload) {
    return payload && payload.data !== undefined ? payload.data : payload;
  }

  function list(payload, key) {
    var value = data(payload);
    if (Array.isArray(value)) {
      return value;
    }
    if (value && Array.isArray(value[key])) {
      return value[key];
    }
    if (value && Array.isArray(value.items)) {
      return value.items;
    }
    return [];
  }

  function projectPath(projectId, suffix) {
    return API_PREFIX + "/projects/" + encodeURIComponent(projectId) + suffix;
  }

  function getProjects() {
    return list(request("GET", API_PREFIX + "/projects?status=active"), "projects").map(function (project) {
      return {
        id: project.id,
        name: project.name,
        description: project.description || ""
      };
    });
  }

  function getProjectCollections(input) {
    return list(request("GET", projectPath(input.projectId, "/scenes")), "scenes").map(function (scene) {
      return {
        id: scene.id,
        parent_id: scene.parentId || "",
        name: scene.name,
        type: scene.type || "scene",
        path: scene.path || scene.name,
        metadata: scene.metadata || {},
        has_assets: true
      };
    });
  }

  function allTasks(projectId) {
    var tasks = [];
    var cursor = "";
    while (true) {
      var path = projectPath(projectId, "/tasks?limit=" + PAGE_LIMIT);
      if (cursor) {
        path += "&cursor=" + encodeURIComponent(cursor);
      }
      var payload = request("GET", path);
      var page = data(payload);
      list(payload, "tasks").forEach(function (task) {
        tasks.push(task);
      });
      cursor = page && (page.nextCursor || page.next_cursor) || "";
      if (!cursor) {
        return tasks;
      }
    }
  }

  function getProjectAssets(input) {
    return allTasks(input.projectId).map(function (task) {
      var assignees = (task.assignees || []).map(function (assignee) {
        return typeof assignee === "string" ? assignee : assignee.id;
      });
      return {
        id: task.id,
        parent_id: task.sceneId || "",
        name: task.name,
        type: "asset",
        status: task.statusId || "",
        assignees: assignees,
        due_date: task.dueDate || "",
        asset_type: task.taskType && task.taskType.name || task.taskTypeName || "Task",
        asset_type_id: task.taskTypeId || "",
        description: task.description || "",
        metadata: {
          department_id: task.departmentId || "",
          difficulty_id: task.difficultyId || "",
          source_version: task.version || 0,
          updated_at: task.updatedAt || ""
        }
      };
    });
  }

  function getCollectionTypes() {
    return [{ id: "scene", name: "Scene", for_entity: "collection" }];
  }

  function getAssetTypes(input) {
    return list(request("GET", projectPath(input.projectId, "/task-types")), "taskTypes").map(function (type) {
      return { id: type.id, name: type.name, for_entity: "task" };
    });
  }

  function getTaskStatuses(input) {
    return list(request("GET", projectPath(input.projectId, "/task-statuses")), "taskStatuses").map(function (status) {
      return {
        id: status.id,
        name: status.name,
        short_name: status.shortName || status.slug || "",
        color: status.color || ""
      };
    });
  }

  function updateAssetStatus(input) {
    request("PATCH", projectPath(input.projectId, "/tasks/" + encodeURIComponent(input.assetId)), {
      statusId: input.status
    });
    return null;
  }

  function fileName(path) {
    return String(path).replace(/\\/g, "/").split("/").pop();
  }

  function contentType(path) {
    var extension = String(path).toLowerCase().split(".").pop();
    var types = {
      gif: "image/gif",
      jpeg: "image/jpeg",
      jpg: "image/jpeg",
      mov: "video/quicktime",
      mp4: "video/mp4",
      png: "image/png",
      webp: "image/webp"
    };
    return types[extension] || "application/octet-stream";
  }

  function uploadPreview(input) {
    var name = fileName(input.filePath);
    var checkpointId = input.assetId + ":" + name;
    clustta.upload({
      method: "POST",
      path: projectPath(input.projectId, "/tasks/" + encodeURIComponent(input.assetId) + "/submissions"),
      filePath: input.filePath,
      fieldName: "file",
      headers: {
        "Clustta-Agent": STAIRWAY_AGENT,
        "Idempotency-Key": checkpointId
      },
      fields: {
        comment: input.comment || "",
        statusId: input.taskStatusId || "",
        checkpointId: checkpointId,
        fileName: name,
        contentType: contentType(input.filePath)
      }
    });
    return null;
  }

  function getExternalEntityURL(input) {
    return String(input.apiUrl).replace(/\/$/, "")
      + "/projects/" + encodeURIComponent(input.projectId)
      + "/tasks/" + encodeURIComponent(input.entityId);
  }

  clustta.register({
    getProjects: getProjects,
    getProjectCollections: getProjectCollections,
    getProjectAssets: getProjectAssets,
    getCollectionTypes: getCollectionTypes,
    getAssetTypes: getAssetTypes,
    getTaskStatuses: getTaskStatuses,
    updateAssetStatus: updateAssetStatus,
    uploadPreview: uploadPreview,
    getExternalEntityURL: getExternalEntityURL
  });
}());
