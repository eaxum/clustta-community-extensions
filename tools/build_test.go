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
	for _, id := range []string{"ayon", "kitsu", "stairway"} {
		packagePath := filepath.Join(destination, id+"-1.0.0.clx")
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
