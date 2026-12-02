package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/dop251/goja"
)

type manifest struct {
	Icon       string `json:"icon"`
	Maintainer string `json:"maintainer"`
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
			handlers := loadHandlers(t, extensionID)
			for _, method := range requiredHandlers {
				if _, callable := goja.AssertFunction(handlers.Get(method)); !callable {
					t.Fatalf("%s does not register %s", extensionID, method)
				}
			}
		})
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
			if metadata.Icon == "" {
				return
			}
			if _, err := os.Stat(filepath.Join("..", "extensions", extensionID, filepath.FromSlash(metadata.Icon))); err != nil {
				t.Fatalf("declared icon is missing: %v", err)
			}
		})
	}
}

func loadHandlers(t *testing.T, extensionID string) *goja.Object {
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
	if err := sdk.Set("http", func() map[string]any {
		return map[string]any{"status": 200, "body": map[string]any{}}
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
	if err := vm.Set("clustta", sdk); err != nil {
		t.Fatal(err)
	}
	if _, err := vm.RunScript(entrypoint, string(script)); err != nil {
		t.Fatal(err)
	}
	if handlers == nil {
		t.Fatalf("%s did not register handlers", extensionID)
	}
	return handlers
}
