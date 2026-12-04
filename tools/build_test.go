package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildAllCreatesInstallablePackages(t *testing.T) {
	destination := t.TempDir()
	if err := buildAll(filepath.Join("..", "extensions"), destination); err != nil {
		t.Fatal(err)
	}
	versions := map[string]string{
		"ayon":     "1.0.0",
		"kitsu":    "1.0.0",
		"stairway": "1.1.0",
	}
	for id, version := range versions {
		packagePath := filepath.Join(destination, id+"-"+version+".clx")
		archive, err := zip.OpenReader(packagePath)
		if err != nil {
			t.Fatal(err)
		}
		entries := map[string]bool{}
		for _, file := range archive.File {
			entries[file.Name] = true
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		if !entries[manifestFileName] || !entries["main.js"] {
			t.Fatalf("package %s is missing required files: %#v", id, entries)
		}
		if _, err := os.Stat(packagePath); err != nil {
			t.Fatal(err)
		}
	}
}
