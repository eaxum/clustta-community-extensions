(function () {
  var API_PREFIX = "/external/v1";
  var PAGE_LIMIT = 100;
  var MAX_PAGES = 1000;
  var MAX_UPLOAD_POLLS = 120;
  var UPLOAD_POLL_INTERVAL_MS = 1000;

  function http(method, path, body, headers) {
    return clustta.http({
      method: method,
      path: API_PREFIX + path,
      body: body,
      headers: headers || {}
    });
  }

  function responseData(response) {
    var body = response.body || {};
    return body.data !== undefined ? body.data : body;
  }

  function request(method, path, body, headers) {
    return responseData(http(method, path, body, headers));
  }

  function appendQuery(path, key, value) {
    var separator = path.indexOf("?") === -1 ? "?" : "&";
    return path + separator + encodeURIComponent(key) + "=" + encodeURIComponent(value);
  }

  function collect(path) {
    var items = [];
    var cursor = "";
    for (var pageIndex = 0; pageIndex < MAX_PAGES; pageIndex += 1) {
      var pagePath = appendQuery(path, "limit", PAGE_LIMIT);
      if (cursor) {
        pagePath = appendQuery(pagePath, "cursor", cursor);
      }
      var response = http("GET", pagePath);
      var body = response.body || {};
      var pageItems = body.data || [];
      pageItems.forEach(function (item) {
        items.push(item);
      });
      var page = body.page || {};
      cursor = page.nextCursor || "";
      if (!page.hasMore || !cursor) {
        return items;
      }
    }
    throw new Error("Stairway pagination exceeded its safety limit");
  }

  function sceneDisplayName(scene) {
    if (scene.title) {
      return scene.title;
    }
    return "SC" + String(scene.number).padStart(3, "0");
  }

  function sceneId(scene) {
    if (!scene.id) {
      throw new Error("Stairway returned a scene without an id");
    }
    return scene.id;
  }

  function projectTaskCount(project) {
    var taskCounts = project.taskCounts || {};
    return Object.keys(taskCounts).reduce(function (total, status) {
      return total + Number(taskCounts[status] || 0);
    }, 0);
  }

  function sceneTaskCount(scene) {
    var taskCounts = scene.taskCounts || {};
    return Object.keys(taskCounts).reduce(function (total, status) {
      return total + Number(taskCounts[status] || 0);
    }, 0);
  }

  function getProjects() {
    return collect("/projects").map(function (project) {
      var taskCount = projectTaskCount(project);
      return {
        id: project.id,
        name: project.name,
        description: project.description || "",
        stats: taskCount + (taskCount === 1 ? " task" : " tasks")
      };
    });
  }

  function getProjectScenes(projectId) {
    return collect(appendQuery("/scenes", "projectId", projectId));
  }

  function getProjectEntities(projectId) {
    return collect("/projects/" + encodeURIComponent(projectId) + "/entities");
  }

  function getProjectTasks(projectId) {
    var path = appendQuery("/tasks", "projectId", projectId);
    return collect(appendQuery(path, "sort", "scene"));
  }

  function getEntityTypesById() {
    var entityTypesById = {};
    request("GET", "/entity-types").forEach(function (entityType) {
      entityTypesById[entityType.id] = entityType;
    });
    return entityTypesById;
  }

  function mapSceneCollection(scene) {
    var name = sceneDisplayName(scene);
    var taskCount = sceneTaskCount(scene);
    return {
      id: sceneId(scene),
      name: name,
      type: "scene",
      entity_type: "scene",
      path: name,
      metadata: {
        number: scene.number,
        title: scene.title,
        description: scene.description,
        sort_order: scene.sortOrder,
        task_counts: scene.taskCounts || {}
      },
      has_assets: taskCount > 0
    };
  }

  function entityDirectoryScope(entityType) {
    var normalizedType = String(entityType || "").toLowerCase();
    if (normalizedType === "sequence" || normalizedType === "shot" || normalizedType === "scene") {
      return normalizedType;
    }
    return "asset";
  }

  function mapEntityCollection(entity, entityTypesById) {
    if (!entity.id) {
      throw new Error("Stairway returned an entity without an id");
    }
    var entityType = entityTypesById[entity.type] || {};
    return {
      id: entity.id,
      parent_id: entity.parentId || "",
      name: entity.name,
      type: entityType.name || entity.type,
      entity_type: entityDirectoryScope(entity.type),
      path: entity.name,
      metadata: {
        description: entity.description,
        data: entity.data || {},
        external_entity_type: entity.type,
        task_counts: entity.taskCounts || {},
        source_version: entity.version,
        updated_at: entity.updatedAt
      },
      has_assets: Number(entity.taskCount || 0) > 0
    };
  }

  function getProjectCollections(input) {
    var tasks = getProjectTasks(input.projectId);
    var sceneOnlyTaskParents = {};
    tasks.forEach(function (task) {
      if (!task.entityId && task.sceneId) {
        sceneOnlyTaskParents[task.sceneId] = true;
      }
    });
    var scenes = getProjectScenes(input.projectId).filter(function (scene) {
      return !!sceneOnlyTaskParents[scene.id];
    }).map(mapSceneCollection);
    var entityTypesById = getEntityTypesById();
    var entities = getProjectEntities(input.projectId).map(function (entity) {
      return mapEntityCollection(entity, entityTypesById);
    });
    return scenes.concat(entities);
  }

  function getTaskTypesById() {
    var taskTypesById = {};
    request("GET", "/task-types").forEach(function (taskType) {
      taskTypesById[taskType.id] = taskType;
    });
    return taskTypesById;
  }

  function assigneeIds(task) {
    if (!task.assignee || !task.assignee.id) {
      return [];
    }
    return [task.assignee.id];
  }

  function getProjectAssets(input) {
    var taskTypesById = getTaskTypesById();
    return getProjectTasks(input.projectId).map(function (task) {
      var parentId = task.entityId || task.sceneId;
      if (!parentId) {
        throw new Error("Stairway task does not reference an entity or scene");
      }
      var taskType = taskTypesById[task.taskType] || {};
      return {
        id: task.id,
        parent_id: parentId,
        name: taskType.name || task.title || task.key,
        type: "asset",
        status: task.status,
        assignees: assigneeIds(task),
        due_date: task.deadlineAt || "",
        asset_type: taskType.name || task.taskType,
        asset_type_id: task.taskType,
        description: task.description || task.title || "",
        metadata: {
          key: task.key,
          title: task.title,
          scene_number: task.sceneNumber,
          scene_id: task.sceneId,
          entity_id: task.entityId,
          entity: task.entity || null,
          department_id: task.departmentId,
          difficulty: task.difficulty,
          allowed_transitions: task.allowedTransitions || [],
          source_version: task.version,
          updated_at: task.updatedAt,
          deleted_at: task.deletedAt
        }
      };
    });
  }

  function getCollectionTypes() {
    var types = request("GET", "/entity-types").map(function (entityType) {
      return {
        id: entityType.id,
        name: entityType.name
      };
    });
    var hasScene = types.some(function (entityType) {
      return entityType.id === "scene";
    });
    if (!hasScene) {
      types.push({ id: "scene", name: "Scene" });
    }
    return types;
  }

  function getAssetTypes() {
    return request("GET", "/task-types").map(function (taskType) {
      return {
        id: taskType.id,
        name: taskType.name,
        for_entity: taskType.forEntity || "scene"
      };
    });
  }

  function getTaskStatuses() {
    return [];
  }

  function updateAssetStatus() {
    throw new Error("Stairway status updates are not supported yet");
  }

  function contentType(filePath) {
    var extension = filePath.toLowerCase().split(".").pop();
    var contentTypes = {
      png: "image/png",
      jpg: "image/jpeg",
      jpeg: "image/jpeg",
      webp: "image/webp",
      gif: "image/gif",
      mp4: "video/mp4",
      webm: "video/webm",
      mov: "video/quicktime",
      pdf: "application/pdf"
    };
    if (!contentTypes[extension]) {
      throw new Error("Stairway does not accept this preview file type");
    }
    return contentTypes[extension];
  }

  function fileName(filePath) {
    return filePath.replace(/\\/g, "/").split("/").pop();
  }

  function idempotencyKey(input, operation) {
    var source = input.checkpointId || input.assetId;
    return "clustta-" + source + "-" + operation;
  }

  function waitForReadyUpload(uploadId) {
    for (var attempt = 0; attempt < MAX_UPLOAD_POLLS; attempt += 1) {
      var upload = request("GET", "/uploads/" + encodeURIComponent(uploadId));
      if (upload.status === "ready") {
        return upload;
      }
      if (upload.status === "rejected" || upload.status === "expired") {
        throw new Error(upload.rejectionReason || "Stairway rejected the preview upload");
      }
      clustta.sleep(UPLOAD_POLL_INTERVAL_MS);
    }
    throw new Error("Stairway did not finish processing the preview upload");
  }

  function uploadPreview(input) {
    var previewContentType = contentType(input.filePath);
    var upload = request("POST", "/uploads", {
      fileName: fileName(input.filePath),
      contentType: previewContentType,
      sizeBytes: input.fileSize,
      taskId: input.assetId
    }, {
      "Idempotency-Key": idempotencyKey(input, "upload")
    });
    if (!upload.upload || !upload.upload.url) {
      throw new Error("Stairway did not provide a preview upload URL");
    }
    clustta.uploadRaw({
      method: upload.upload.method || "PUT",
      path: upload.upload.url,
      filePath: input.filePath,
      contentType: previewContentType,
      headers: upload.upload.headers || {},
      skipAuthentication: true
    });
    var completedUpload = request("POST", "/uploads/" + encodeURIComponent(upload.id) + "/complete", {});
    if (completedUpload.status === "rejected" || completedUpload.status === "expired") {
      throw new Error(completedUpload.rejectionReason || "Stairway rejected the preview upload");
    }
    if (completedUpload.status !== "ready") {
      waitForReadyUpload(upload.id);
    }
    var attachment = { uploadId: upload.id };
    if (input.comment) {
      attachment.comment = input.comment;
    }
    request("POST", "/tasks/" + encodeURIComponent(input.assetId) + "/previews", attachment, {
      "Idempotency-Key": idempotencyKey(input, "preview")
    });
    return null;
  }

  clustta.register({
    getProjects: getProjects,
    getProjectCollections: getProjectCollections,
    getProjectAssets: getProjectAssets,
    getCollectionTypes: getCollectionTypes,
    getAssetTypes: getAssetTypes,
    getTaskStatuses: getTaskStatuses,
    updateAssetStatus: updateAssetStatus,
    uploadPreview: uploadPreview
  });
}());
