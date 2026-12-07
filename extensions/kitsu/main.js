(function () {
  function request(method, path, body) {
    return clustta.http({
      method: method,
      path: path,
      body: body
    }).body;
  }

  function projectPath(projectId, suffix) {
    return "/api/data/projects/" + encodeURIComponent(projectId) + suffix;
  }

  function getProjects() {
    return request("GET", "/api/data/projects").map(function (project) {
      return {
        id: project.id,
        name: project.name,
        description: project.description || ""
      };
    });
  }

  function getProjectCollections(input) {
    var assetTypes = [];
    try {
      assetTypes = request("GET", "/api/data/asset-types") || [];
    } catch (error) {
      assetTypes = [];
    }
    var assetTypeNames = {};
    var collections = assetTypes.map(function (assetType) {
      assetTypeNames[assetType.id] = assetType.name;
      return {
        id: "asset-type-" + assetType.id,
        name: assetType.name,
        type: "folder",
        path: assetType.name,
        has_assets: false
      };
    });

    var episodes = request("GET", projectPath(input.projectId, "/episodes"));
    episodes.forEach(function (episode) {
      collections.push({
        id: episode.id,
        parent_id: input.projectId,
        name: episode.name,
        type: "episode",
        path: episode.name,
        has_assets: false
      });
    });

    var sequences = request("GET", projectPath(input.projectId, "/sequences"));
    sequences.forEach(function (sequence) {
      collections.push({
        id: sequence.id,
        parent_id: sequence.parent_id || "",
        name: sequence.name,
        type: "sequence",
        path: sequence.name,
        has_assets: false
      });
    });

    var shots = request("GET", projectPath(input.projectId, "/shots"));
    shots.forEach(function (shot) {
      collections.push({
        id: shot.id,
        parent_id: shot.sequence_id || shot.parent_id || "",
        name: shot.name,
        type: "shot",
        path: shot.name,
        has_assets: true
      });
    });

    var edits = request("GET", projectPath(input.projectId, "/edits"));
    edits.forEach(function (edit) {
      collections.push({
        id: edit.id,
        parent_id: edit.episode_id || edit.parent_id || "",
        name: edit.name,
        type: "edit",
        path: edit.name,
        metadata: edit.data || {},
        has_assets: true
      });
    });

    var assets = request("GET", projectPath(input.projectId, "/assets"));
    assets.forEach(function (asset) {
      var assetTypeId = asset.entity_type_id || "";
      var assetTypeName = asset.asset_type_name || assetTypeNames[assetTypeId] || "Asset";
      collections.push({
        id: asset.id,
        parent_id: assetTypeId ? "asset-type-" + assetTypeId : "",
        name: asset.name,
        type: assetTypeName,
        path: asset.name,
        metadata: asset.data || {},
        has_assets: true
      });
    });
    return collections;
  }

  function getProjectAssets(input) {
    var taskTypes = request("GET", "/api/data/task-types");
    var taskTypeNames = {};
    taskTypes.forEach(function (taskType) {
      taskTypeNames[taskType.id] = taskType.name;
    });
    var tasks = request("GET", projectPath(input.projectId, "/tasks"));
    return tasks.map(function (task) {
      var taskTypeName = task.task_type_name || taskTypeNames[task.task_type_id] || task.name;
      return {
        id: task.id,
        parent_id: task.entity_id,
        name: taskTypeName,
        type: "asset",
        status: task.task_status_id,
        assignees: task.assignees || [],
        asset_type: taskTypeName,
        asset_type_id: task.task_type_id,
        description: task.description || ""
      };
    });
  }

  function getCollectionTypes() {
    var types = [
      { id: "episode", name: "Episode" },
      { id: "sequence", name: "Sequence" },
      { id: "shot", name: "Shot" },
      { id: "edit", name: "Edit" }
    ];
    try {
      var assetTypes = request("GET", "/api/data/asset-types");
      assetTypes.forEach(function (assetType) {
        types.push({ id: assetType.id, name: assetType.name });
      });
    } catch (error) {
      return types;
    }
    return types;
  }

  function getAssetTypes(input) {
    var taskTypes = request("GET", "/api/data/task-types");
    var taskTypesById = {};
    taskTypes.forEach(function (taskType) {
      taskTypesById[taskType.id] = taskType;
    });
    try {
      var tasks = request("GET", projectPath(input.projectId, "/tasks"));
      var used = {};
      tasks.forEach(function (task) {
        used[task.task_type_id] = true;
      });
      return Object.keys(used).filter(function (id) {
        return !!taskTypesById[id];
      }).map(function (id) {
        var taskType = taskTypesById[id];
        return { id: taskType.id, name: taskType.name, for_entity: taskType.for_entity || "" };
      });
    } catch (error) {
      return taskTypes.map(function (taskType) {
        return { id: taskType.id, name: taskType.name, for_entity: taskType.for_entity || "" };
      });
    }
  }

  function getTaskStatuses() {
    return request("GET", "/api/data/task-status").map(function (status) {
      return {
        id: status.id,
        name: status.name,
        short_name: status.short_name,
        color: status.color
      };
    });
  }

  function updateAssetStatus(input) {
    request("POST", "/api/actions/tasks/" + encodeURIComponent(input.assetId) + "/comment", {
      task_status_id: input.status,
      comment: ""
    });
    return null;
  }

  function uploadPreview(input) {
    var taskStatusId = input.taskStatusId;
    if (!taskStatusId) {
      var task = request("GET", "/api/data/tasks/" + encodeURIComponent(input.assetId));
      taskStatusId = task.task_status_id;
    }
    var comment = request("POST", "/api/actions/tasks/" + encodeURIComponent(input.assetId) + "/comment", {
      task_status_id: taskStatusId,
      comment: input.comment || ""
    });
    var preview = request(
      "POST",
      "/api/actions/tasks/" + encodeURIComponent(input.assetId) + "/comments/" + encodeURIComponent(comment.id) + "/add-preview",
      {}
    );
    clustta.upload({
      method: "POST",
      path: "/api/pictures/preview-files/" + encodeURIComponent(preview.id),
      filePath: input.filePath,
      fieldName: "file"
    });
    return null;
  }

  function getExternalEntityURL(input) {
    var rawApiUrl = String(input.apiUrl || "").trim();
    if (!/^https?:\/\/[^/?#]+/i.test(rawApiUrl)) {
      return "";
    }
    var baseUrl = rawApiUrl.split("#")[0].split("?")[0].replace(/\/+$/, "");
    var parentId = input.parentId || "";
    var parentType = input.parentType || "";
    if (!parentId && input.entityId) {
      var task = request("GET", "/api/data/tasks/" + encodeURIComponent(input.entityId));
      parentId = task && task.entity_id ? task.entity_id : "";
    }
    if (!input.projectId || !parentId) {
      return "";
    }
    var section = String(parentType).trim().toLowerCase() === "shot" ? "shots" : "assets";
    return baseUrl + "/productions/" + encodeURIComponent(input.projectId) + "/" + section + "/" + encodeURIComponent(parentId);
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
