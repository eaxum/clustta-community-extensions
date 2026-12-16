package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

type manifest struct {
	Icon       string       `json:"icon"`
	Maintainer string       `json:"maintainer"`
	Mapping    *mappingSpec `json:"mapping"`
}

type mappingSpec struct {
	DefaultPreset string `json:"defaultPreset"`
	Presets       []struct {
		ID        string `json:"id"`
		Templates []struct {
			ID         string `json:"id"`
			EntityType string `json:"entityType"`
			Template   string `json:"template"`
		} `json:"templates"`
	} `json:"presets"`
	Placeholders []struct {
		Key    string `json:"key"`
		Label  string `json:"label"`
		Sample string `json:"sample"`
	} `json:"placeholders"`
	Capabilities struct {
		DirectoryMapping bool `json:"directoryMapping"`
		TaskOutputs      bool `json:"taskOutputs"`
		StatusMapping    bool `json:"statusMapping"`
		AssetTemplates   bool `json:"assetTemplates"`
	} `json:"capabilities"`
}

var requiredHandlers = []string{
	"getProjects",
	"getProjectCollections",
	"getProjectAssets",
	"getCollectionTypes",
	"getAssetTypes",
	"getTaskStatuses",
	"updateAssetStatus",
	"uploadPreview",
}

func TestExtensionsRegisterIntegrationContract(t *testing.T) {
	for _, extensionID := range []string{"ayon", "kitsu", "stairway"} {
		t.Run(extensionID, func(t *testing.T) {
			_, handlers := loadHandlers(t, extensionID)
			for _, method := range requiredHandlers {
				if _, callable := goja.AssertFunction(handlers.Get(method)); !callable {
					t.Fatalf("%s does not register %s", extensionID, method)
				}
			}
		})
	}
}

func TestStairwayMapsSceneIDsAndTaskParents(t *testing.T) {
	vm, handlers := loadHandlersWithHTTP(t, "stairway", func(call goja.FunctionCall) any {
		request := call.Argument(0).Export().(map[string]any)
		path := request["path"].(string)
		switch {
		case path == "/external/v1/task-types":
			return map[string]any{"status": 200, "body": map[string]any{
				"data": []map[string]any{{"id": "animation", "name": "Animation"}},
			}}
		case path == "/external/v1/entity-types":
			return map[string]any{"status": 200, "body": map[string]any{
				"data": []map[string]any{},
			}}
		case strings.Contains(path, "/external/v1/scenes?"):
			if !strings.Contains(path, "projectId=project-1") {
				t.Fatalf("Stairway scene request is missing projectId: %s", path)
			}
			return map[string]any{"status": 200, "body": map[string]any{
				"data": []map[string]any{{
					"id": "scene-12", "number": 12, "title": "Opening",
					"taskCounts": map[string]any{"claimed": 1},
				}},
				"page": map[string]any{"hasMore": false, "nextCursor": nil},
			}}
		case path == "/external/v1/projects/project-1/entities?limit=100":
			return map[string]any{"status": 200, "body": map[string]any{
				"data": []map[string]any{},
				"page": map[string]any{"hasMore": false, "nextCursor": nil},
			}}
		case strings.Contains(path, "/external/v1/tasks?"):
			return map[string]any{"status": 200, "body": map[string]any{
				"data": []map[string]any{{
					"id": "task-1", "key": "S012-A", "title": "Animate shot",
					"sceneId": "scene-12", "sceneNumber": 12,
					"taskType": "animation", "status": "claimed",
				}},
				"page": map[string]any{"hasMore": false, "nextCursor": nil},
			}}
		default:
			t.Fatalf("unexpected Stairway request: %s", path)
			return nil
		}
	})

	collections := invokeHandler(t, vm, handlers, "getProjectCollections", map[string]any{"projectId": "project-1"})
	if collections[0]["id"] != "scene-12" || collections[0]["name"] != "Opening" || collections[0]["entity_type"] != "scene" {
		t.Fatalf("unexpected scene mapping: %#v", collections[0])
	}
	assets := invokeHandler(t, vm, handlers, "getProjectAssets", map[string]any{"projectId": "project-1"})
	if assets[0]["parent_id"] != "scene-12" || assets[0]["asset_type_id"] != "animation" {
		t.Fatalf("unexpected task mapping: %#v", assets[0])
	}
	statuses := invokeHandler(t, vm, handlers, "getTaskStatuses", map[string]any{})
	if len(statuses) != 0 {
		t.Fatalf("expected Stairway statuses to remain stubbed: %#v", statuses)
	}
}

func TestKitsuSeparatesAssetScopeFromCollectionType(t *testing.T) {
	vm, handlers := loadHandlersWithHTTP(t, "kitsu", func(call goja.FunctionCall) any {
		request := call.Argument(0).Export().(map[string]any)
		path := request["path"].(string)
		body := []map[string]any{}
		switch path {
		case "/api/data/asset-types":
			body = []map[string]any{{"id": "character-type", "name": "Character"}}
		case "/api/data/projects/project-1/assets":
			body = []map[string]any{{"id": "hero", "name": "Hero", "entity_type_id": "character-type"}}
		case "/api/data/projects/project-1/episodes",
			"/api/data/projects/project-1/sequences",
			"/api/data/projects/project-1/shots",
			"/api/data/projects/project-1/edits":
		default:
			t.Fatalf("unexpected Kitsu request: %s", path)
		}
		return map[string]any{"status": 200, "body": body}
	})

	collections := invokeHandler(t, vm, handlers, "getProjectCollections", map[string]any{"projectId": "project-1"})
	var hero map[string]any
	for _, collection := range collections {
		if collection["id"] == "hero" {
			hero = collection
			break
		}
	}
	if hero == nil || hero["type"] != "Character" || hero["entity_type"] != "asset" {
		t.Fatalf("unexpected Kitsu asset mapping: %#v", hero)
	}
}

func TestAyonCollectionsDeclareEntityScope(t *testing.T) {
	vm, handlers := loadHandlersWithHTTP(t, "ayon", func(call goja.FunctionCall) any {
		request := call.Argument(0).Export().(map[string]any)
		path := request["path"].(string)
		if path != "/api/projects/project-1/hierarchy" {
			t.Fatalf("unexpected AYON request: %s", path)
		}
		return map[string]any{"status": 200, "body": map[string]any{
			"hierarchy": []map[string]any{{
				"id": "shot-1", "name": "sh010", "label": "SH010", "folderType": "Shot", "children": []map[string]any{},
			}},
		}}
	})

	collections := invokeHandler(t, vm, handlers, "getProjectCollections", map[string]any{"projectId": "project-1"})
	if len(collections) != 1 || collections[0]["entity_type"] != "shot" {
		t.Fatalf("unexpected AYON collection mapping: %#v", collections)
	}
}

func TestKitsuBuildsExternalEntityURL(t *testing.T) {
	vm, handlers := loadHandlers(t, "kitsu")
	fn, callable := goja.AssertFunction(handlers.Get("getExternalEntityURL"))
	if !callable {
		t.Fatal("kitsu does not register getExternalEntityURL")
	}

	call := func(parentType string) string {
		arg := vm.ToValue(map[string]any{
			"apiUrl":     "https://kitsu.example.com/studio/?source=clustta#fragment",
			"projectId":  "project-id",
			"entityId":   "task-id",
			"parentId":   "entity-id",
			"parentType": parentType,
		})
		value, err := fn(goja.Undefined(), arg)
		if err != nil {
			t.Fatalf("getExternalEntityURL failed: %v", err)
		}
		return value.String()
	}

	if got := call("Shot"); got != "https://kitsu.example.com/studio/productions/project-id/shots/entity-id" {
		t.Fatalf("unexpected shot url: %q", got)
	}
	if got := call("Character"); got != "https://kitsu.example.com/studio/productions/project-id/assets/entity-id" {
		t.Fatalf("unexpected asset url: %q", got)
	}
}

func TestExtensionPackageMetadata(t *testing.T) {
	for _, extensionID := range []string{"ayon", "kitsu", "stairway"} {
		t.Run(extensionID, func(t *testing.T) {
			manifestPath := filepath.Join("..", "extensions", extensionID, "manifest.json")
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			metadata := manifest{}
			if err := json.Unmarshal(data, &metadata); err != nil {
				t.Fatal(err)
			}
			if metadata.Maintainer != "Eaxum" {
				t.Fatalf("expected Eaxum maintainer, got %q", metadata.Maintainer)
			}
			if metadata.Mapping == nil || metadata.Mapping.DefaultPreset == "" || len(metadata.Mapping.Presets) == 0 || len(metadata.Mapping.Placeholders) == 0 {
				t.Fatalf("%s manifest must declare mapping defaultPreset, presets, and placeholders", extensionID)
			}
			if !metadata.Mapping.Capabilities.DirectoryMapping {
				t.Fatalf("%s manifest must declare directoryMapping capability", extensionID)
			}
			if metadata.Icon == "" {
				return
			}
			if _, err := os.Stat(filepath.Join("..", "extensions", extensionID, filepath.FromSlash(metadata.Icon))); err != nil {
				t.Fatalf("declared icon is missing: %v", err)
			}
		})
	}
}

func loadHandlers(t *testing.T, extensionID string) (*goja.Runtime, *goja.Object) {
	return loadHandlersWithHTTP(t, extensionID, func(goja.FunctionCall) any {
		return map[string]any{"status": 200, "body": map[string]any{}}
	})
}

func loadHandlersWithHTTP(t *testing.T, extensionID string, httpHandler func(goja.FunctionCall) any) (*goja.Runtime, *goja.Object) {
	t.Helper()
	entrypoint := filepath.Join("..", "extensions", extensionID, "main.js")
	script, err := os.ReadFile(entrypoint)
	if err != nil {
		t.Fatal(err)
	}
	vm := goja.New()
	sdk := vm.NewObject()
	var handlers *goja.Object
	if err := sdk.Set("register", func(call goja.FunctionCall) goja.Value {
		handlers = call.Argument(0).ToObject(vm)
		return goja.Undefined()
	}); err != nil {
		t.Fatal(err)
	}
	if err := sdk.Set("http", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(httpHandler(call))
	}); err != nil {
		t.Fatal(err)
	}
	if err := sdk.Set("upload", func() map[string]any {
		return map[string]any{"status": 200, "body": map[string]any{}}
	}); err != nil {
		t.Fatal(err)
	}
	if err := sdk.Set("uploadRaw", func() map[string]any {
		return map[string]any{"status": 200, "body": map[string]any{}}
	}); err != nil {
		t.Fatal(err)
	}
	if err := sdk.Set("sleep", func() {}); err != nil {
		t.Fatal(err)
	}
	if err := vm.Set("clustta", sdk); err != nil {
		t.Fatal(err)
	}
	if _, err := vm.RunScript(entrypoint, string(script)); err != nil {
		t.Fatal(err)
	}
	if handlers == nil {
		t.Fatalf("%s did not register handlers", extensionID)
	}
	return vm, handlers
}

func invokeHandler(
	t *testing.T,
	vm *goja.Runtime,
	handlers *goja.Object,
	name string,
	input map[string]any,
) []map[string]any {
	t.Helper()
	handler, callable := goja.AssertFunction(handlers.Get(name))
	if !callable {
		t.Fatalf("handler %s is not callable", name)
	}
	result, err := handler(goja.Undefined(), vm.ToValue(input))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(result.Export())
	if err != nil {
		t.Fatal(err)
	}
	items := []map[string]any{}
	if err := json.Unmarshal(data, &items); err != nil {
		t.Fatal(err)
	}
	return items
}
