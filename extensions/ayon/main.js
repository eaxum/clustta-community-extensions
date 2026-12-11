(function () {
  var TASKS_QUERY = "query TasksQuery($projectName: String!, $pageSize: Int!, $after: String) { project(name: $projectName) { tasks(first: $pageSize, after: $after) { edges { node { id name label taskType folderId status assignees active } } pageInfo { endCursor hasNextPage } } } }";
  var TASK_PAGE_SIZE = 300;

  function request(method, path, body, headers) {
    return clustta.http({
      method: method,
      path: path,
      body: body,
      headers: headers || {}
    }).body;
  }

  function projectPath(projectId, suffix) {
    return "/api/projects/" + encodeURIComponent(projectId) + suffix;
  }

  function decodeList(payload, key) {
    if (Array.isArray(payload)) {
      return payload;
    }
    return payload && Array.isArray(payload[key]) ? payload[key] : [];
  }

  function getProjects() {
    var payload = request("GET", "/api/projects?active=true");
    return decodeList(payload, "projects").map(function (project) {
      return {
        id: project.name,
        name: project.name,
        stats: project.code || ""
      };
    });
  }

  function appendFolders(result, folders, parentId, parentPath) {
    (folders || []).forEach(function (folder) {
      var name = folder.label || folder.name;
      var path = parentPath.replace(/\/$/, "") + "/" + folder.name + "/";
      var resolvedParent = folder.parentId || parentId || "";
      result.push({
        id: folder.id,
        parent_id: resolvedParent,
        name: name,
        type: folder.folderType,
        entity_type: String(folder.folderType || "folder").toLowerCase(),
        path: path,
        has_assets: !!folder.hasTasks
      });
      appendFolders(result, folder.children, folder.id, path);
    });
  }

  function getProjectCollections(input) {
    var payload = request("GET", projectPath(input.projectId, "/hierarchy"));
    var result = [];
    appendFolders(result, payload.hierarchy || [], "", "/");
    return result;
  }

  function getTasks(projectId) {
    var tasks = [];
    var cursor = null;
    while (true) {
      var payload = request("POST", "/graphql", {
        query: TASKS_QUERY,
        variables: {
          projectName: projectId,
          pageSize: TASK_PAGE_SIZE,
          after: cursor
        }
      });
      if (payload.errors && payload.errors.length) {
        throw new Error(payload.errors[0].message);
      }
      if (!payload.data || !payload.data.project) {
        throw new Error("AYON project was not found");
      }
      var page = payload.data.project.tasks;
      (page.edges || []).forEach(function (edge) {
        tasks.push(edge.node);
      });
      if (!page.pageInfo.hasNextPage) {
        return tasks;
      }
      if (!page.pageInfo.endCursor) {
        throw new Error("AYON task pagination returned an empty cursor");
      }
      cursor = page.pageInfo.endCursor;
    }
  }

  function getProjectAssets(input) {
    return getTasks(input.projectId).filter(function (task) {
      return task.active;
    }).map(function (task) {
      var name = task.taskType || task.name;
      return {
        id: task.id,
        parent_id: task.folderId,
        name: name,
        type: "asset",
        status: task.status,
        assignees: task.assignees || [],
        asset_type: task.taskType,
        asset_type_id: task.taskType,
        description: task.label || ""
      };
    });
  }

  function collectFolderTypes(folders, types) {
    (folders || []).forEach(function (folder) {
      if (folder.folderType) {
        types[folder.folderType] = {
          id: folder.folderType,
          name: folder.folderType,
          for_entity: "folder"
        };
      }
      collectFolderTypes(folder.children, types);
    });
  }

  function getCollectionTypes(input) {
    var payload = request("GET", projectPath(input.projectId, "/hierarchy"));
    var types = {};
    collectFolderTypes(payload.hierarchy, types);
    return Object.keys(types).map(function (key) { return types[key]; });
  }

  function getAssetTypes(input) {
    var project = request("GET", projectPath(input.projectId, ""));
    return (project.taskTypes || []).map(function (taskType) {
      return { id: taskType.name, name: taskType.name, for_entity: "task" };
    });
  }

  function getTaskStatuses(input) {
    var project = request("GET", projectPath(input.projectId, ""));
    return (project.statuses || []).filter(function (status) {
      return (status.scope || []).indexOf("task") !== -1;
    }).map(function (status) {
      return {
        id: status.name,
        name: status.name,
        short_name: status.shortName,
        color: status.color
      };
    });
  }

  function taskId(assetId) {
    return String(assetId || "").split("::", 1)[0];
  }

  function updateAssetStatus(input) {
    request("PATCH", projectPath(input.projectId, "/tasks/" + encodeURIComponent(taskId(input.assetId))), {
      status: input.status
    });
    return null;
  }

  function contentType(filePath) {
    var extension = String(filePath).toLowerCase().split(".").pop();
    var types = {
      jpg: "image/jpeg",
      jpeg: "image/jpeg",
      png: "image/png",
      gif: "image/gif",
      webp: "image/webp",
      mp4: "video/mp4",
      mov: "video/quicktime"
    };
    return types[extension] || "application/octet-stream";
  }

  function fileName(filePath) {
    return String(filePath).replace(/\\/g, "/").split("/").pop();
  }

  function uploadPreview(input) {
    var id = taskId(input.assetId);
    var type = contentType(input.filePath);
    var upload = clustta.uploadRaw({
      method: "POST",
      path: projectPath(input.projectId, "/files"),
      filePath: input.filePath,
      contentType: type,
      headers: { "X-File-Name": fileName(input.filePath) }
    });
    var activity = request("POST", projectPath(input.projectId, "/tasks/" + encodeURIComponent(id) + "/activities"), {
      activityType: "reviewable",
      body: input.comment || "",
      files: [upload.body.id]
    });
    if (!activity.id) {
      throw new Error("AYON activity response did not contain an id");
    }
    if (type.indexOf("image/") === 0) {
      clustta.uploadRaw({
        method: "POST",
        path: projectPath(input.projectId, "/tasks/" + encodeURIComponent(id) + "/thumbnail"),
        filePath: input.filePath,
        contentType: type
      });
    }
    if (input.taskStatusId) {
      updateAssetStatus({
        projectId: input.projectId,
        assetId: id,
        status: input.taskStatusId
      });
    }
    return null;
  }

  function getExternalEntityURL(input) {
    var id = taskId(input.entityId);
    var payload = request("POST", projectPath(input.projectId, "/uris"), {
      entityType: "task",
      ids: [id]
    });
    if (!payload.uris || payload.uris.length !== 1 || !payload.uris[0].uri) {
      throw new Error("AYON task did not resolve to one entity URI");
    }
    return String(input.apiUrl).replace(/\/$/, "") + "/projects/" + encodeURIComponent(input.projectId) + "/browser?uri=" + encodeURIComponent(payload.uris[0].uri);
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
