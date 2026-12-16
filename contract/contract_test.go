package contract

import (
	"encoding/json"
	"errors"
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

type kitsuPreviewCall struct {
	path string
	body any
}

type kitsuMock struct {
	previews       any   // body returned by GET /tasks/<id>/previews
	previewsErr    error // makes the pre-check lookup fail
	addPreviewErr  error
	commentPosts   int
	previewLookups int
	addPreviews    []kitsuPreviewCall
}

// kitsuUploadPreview runs the Kitsu uploadPreview handler against a mocked
// clustta.http and returns the add-preview request body that was sent.
func kitsuUploadPreview(t *testing.T, input map[string]any, addPreviewErr error) (calls []kitsuPreviewCall, err error) {
	t.Helper()
	mock := &kitsuMock{addPreviewErr: addPreviewErr}
	err = mock.run(t, input)
	return mock.addPreviews, err
}

func (m *kitsuMock) run(t *testing.T, input map[string]any) (err error) {
	t.Helper()
	vm, handlers := loadHandlersWithHTTP(t, "kitsu", func(call goja.FunctionCall) any {
		request := call.Argument(0).Export().(map[string]any)
		path := request["path"].(string)
		switch {
		case request["method"] == "GET" && strings.HasSuffix(path, "/previews"):
			m.previewLookups++
			if m.previewsErr != nil {
				return m.previewsErr
			}
			body := m.previews
			if body == nil {
				body = []any{}
			}
			return map[string]any{"status": 200, "body": body}
		case strings.HasSuffix(path, "/comment"):
			m.commentPosts++
			return map[string]any{"status": 201, "body": map[string]any{"id": "comment-1"}}
		case strings.HasSuffix(path, "/add-preview"):
			m.addPreviews = append(m.addPreviews, kitsuPreviewCall{path: path, body: request["body"]})
			if m.addPreviewErr != nil {
				return m.addPreviewErr
			}
			return map[string]any{"status": 201, "body": map[string]any{"id": "preview-1"}}
		default:
			t.Fatalf("unexpected Kitsu request: %s", path)
			return nil
		}
	})
	handler, callable := goja.AssertFunction(handlers.Get("uploadPreview"))
	if !callable {
		t.Fatal("kitsu does not register uploadPreview")
	}
	_, err = handler(goja.Undefined(), vm.ToValue(input))
	return err
}

func kitsuPreviewInput(extra map[string]any) map[string]any {
	input := map[string]any{"assetId": "task-1", "taskStatusId": "status-1", "filePath": "/tmp/preview.png"}
	for key, value := range extra {
		input[key] = value
	}
	return input
}

func TestKitsuUploadPreviewSendsCheckpointVersionAsRevision(t *testing.T) {
	calls, err := kitsuUploadPreview(t, kitsuPreviewInput(map[string]any{"checkpointVersion": 5}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected one add-preview call, got %d", len(calls))
	}
	body, ok := calls[0].body.(map[string]any)
	if !ok || len(body) != 1 || body["revision"] != int64(5) {
		t.Fatalf("expected body {revision: 5}, got %#v", calls[0].body)
	}
}

func TestKitsuUploadPreviewOmitsRevisionWithoutValidCheckpointVersion(t *testing.T) {
	cases := map[string]map[string]any{
		"absent":   {},
		"zero":     {"checkpointVersion": 0},
		"negative": {"checkpointVersion": -3},
		"float":    {"checkpointVersion": 2.5},
		"string":   {"checkpointVersion": "5"},
		"null":     {"checkpointVersion": nil},
		"bool":     {"checkpointVersion": true},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			calls, err := kitsuUploadPreview(t, kitsuPreviewInput(extra), nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != 1 {
				t.Fatalf("expected one add-preview call, got %d", len(calls))
			}
			body, ok := calls[0].body.(map[string]any)
			if !ok || len(body) != 0 {
				t.Fatalf("expected empty body, got %#v", calls[0].body)
			}
		})
	}
}

func TestKitsuUploadPreviewSurfacesDuplicateRevision(t *testing.T) {
	zouErr := errors.New(`extension HTTP request returned status 400: {"error":true,"message":"Revision 5 already exists for this task. Choose a different revision number, or omit it to let the revision auto-increment."}`)
	calls, err := kitsuUploadPreview(t, kitsuPreviewInput(map[string]any{"checkpointVersion": 5}), zouErr)
	if err == nil {
		t.Fatal("expected duplicate revision error")
	}
	if len(calls) != 1 {
		t.Fatalf("duplicate revision must not be retried, got %d add-preview calls", len(calls))
	}
	for _, want := range []string{
		"Kitsu already has revision 5 for this task",
		"the comment was posted but the preview for Clustta checkpoint v0005 was not attached",
		"Revision 5 already exists for this task",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err.Error(), want)
		}
	}
}

func TestKitsuUploadPreviewPreCheckHitSkipsComment(t *testing.T) {
	mock := &kitsuMock{previews: []any{
		map[string]any{"revision": 4, "position": 1},
		map[string]any{"revision": 5, "position": 1},
	}}
	err := mock.run(t, kitsuPreviewInput(map[string]any{"checkpointVersion": 5}))
	if err == nil {
		t.Fatal("expected duplicate revision error")
	}
	want := "Kitsu already has revision 5 for this task \u2014 nothing was uploaded for Clustta checkpoint v0005"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not contain %q", err.Error(), want)
	}
	if mock.commentPosts != 0 || len(mock.addPreviews) != 0 {
		t.Fatalf("pre-check hit must not post a comment or add a preview: comments=%d previews=%d", mock.commentPosts, len(mock.addPreviews))
	}
}

func TestKitsuUploadPreviewPreCheckMissContinues(t *testing.T) {
	// Revision 5 exists only as an extra file (position 2); Zou does not count that as occupied.
	mock := &kitsuMock{previews: []any{
		map[string]any{"revision": 4, "position": 1},
		map[string]any{"revision": 5, "position": 2},
	}}
	if err := mock.run(t, kitsuPreviewInput(map[string]any{"checkpointVersion": 6})); err != nil {
		t.Fatal(err)
	}
	if mock.commentPosts != 1 || len(mock.addPreviews) != 1 {
		t.Fatalf("expected one comment and one add-preview, got %d and %d", mock.commentPosts, len(mock.addPreviews))
	}
	body, _ := mock.addPreviews[0].body.(map[string]any)
	if body["revision"] != int64(6) {
		t.Fatalf("expected revision 6, got %#v", mock.addPreviews[0].body)
	}
	mock = &kitsuMock{previews: []any{map[string]any{"revision": 5, "position": 2}}}
	if err := mock.run(t, kitsuPreviewInput(map[string]any{"checkpointVersion": 5})); err != nil {
		t.Fatalf("position-2 preview must not count as a duplicate: %v", err)
	}
}

func TestKitsuUploadPreviewPreCheckFailureFallsThrough(t *testing.T) {
	for name, mock := range map[string]*kitsuMock{
		"lookup error":    {previewsErr: errors.New("extension HTTP request returned status 403")},
		"unexpected body": {previews: map[string]any{"message": "nope"}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := mock.run(t, kitsuPreviewInput(map[string]any{"checkpointVersion": 5})); err != nil {
				t.Fatal(err)
			}
			if mock.commentPosts != 1 || len(mock.addPreviews) != 1 {
				t.Fatalf("expected normal flow, got %d comments and %d add-previews", mock.commentPosts, len(mock.addPreviews))
			}
		})
	}
}

func TestKitsuUploadPreviewSkipsPreCheckWithoutRevision(t *testing.T) {
	mock := &kitsuMock{}
	if err := mock.run(t, kitsuPreviewInput(nil)); err != nil {
		t.Fatal(err)
	}
	if mock.previewLookups != 0 {
		t.Fatalf("expected no previews lookup without a checkpoint version, got %d", mock.previewLookups)
	}
}

func TestKitsuUploadPreviewPropagatesOtherErrors(t *testing.T) {
	cases := map[string]error{
		"server error":      errors.New("extension HTTP request returned status 500"),
		"other bad request": errors.New(`extension HTTP request returned status 400: {"error":true,"message":"Only one preview file is allowed per revision for this project."}`),
		"old client 400":    errors.New("extension HTTP request returned status 400"),
	}
	for name, zouErr := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := kitsuUploadPreview(t, kitsuPreviewInput(map[string]any{"checkpointVersion": 5}), zouErr)
			if err == nil || !strings.Contains(err.Error(), zouErr.Error()) || strings.Contains(err.Error(), "Kitsu already has revision") {
				t.Fatalf("expected original error %q to propagate unchanged, got %v", zouErr, err)
			}
		})
	}
	t.Run("duplicate message without a sent revision", func(t *testing.T) {
		zouErr := errors.New("extension HTTP request returned status 400: Revision 1 already exists for this task.")
		_, err := kitsuUploadPreview(t, kitsuPreviewInput(nil), zouErr)
		if err == nil || strings.Contains(err.Error(), "Kitsu already has revision") {
			t.Fatalf("expected unchanged error, got %v", err)
		}
	})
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
		result := httpHandler(call)
		if err, ok := result.(error); ok {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(result)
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
