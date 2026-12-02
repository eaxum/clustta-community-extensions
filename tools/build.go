package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const manifestFileName = "manifest.json"

var packageTimestamp = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

type manifest struct {
	ID         string `json:"id"`
	Version    string `json:"version"`
	Entrypoint string `json:"entrypoint"`
}

func main() {
	if err := buildAll("extensions", "dist"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func buildAll(sourceRoot, destinationRoot string) error {
	entries, err := os.ReadDir(sourceRoot)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destinationRoot, 0o755); err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if err := buildExtension(filepath.Join(sourceRoot, entry.Name()), destinationRoot); err != nil {
			return fmt.Errorf("build %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func buildExtension(source, destinationRoot string) error {
	manifestData, err := os.ReadFile(filepath.Join(source, manifestFileName))
	if err != nil {
		return err
	}
	metadata := manifest{}
	if err := json.Unmarshal(manifestData, &metadata); err != nil {
		return fmt.Errorf("invalid manifest: %w", err)
	}
	if metadata.ID == "" || metadata.Version == "" || metadata.Entrypoint == "" {
		return errors.New("manifest id, version, and entrypoint are required")
	}
	if _, err := os.Stat(filepath.Join(source, filepath.FromSlash(metadata.Entrypoint))); err != nil {
		return fmt.Errorf("entrypoint is missing: %w", err)
	}
	files, err := extensionFiles(source)
	if err != nil {
		return err
	}
	packagePath := filepath.Join(destinationRoot, metadata.ID+"-"+metadata.Version+".clx")
	return writePackage(source, packagePath, files)
}

func extensionFiles(source string) ([]string, error) {
	files := []string{}
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	sort.Strings(files)
	return files, err
}

func writePackage(source, packagePath string, files []string) error {
	output, err := os.Create(packagePath)
	if err != nil {
		return err
	}
	writer := zip.NewWriter(output)
	for _, name := range files {
		if strings.Contains(name, "..") {
			return errors.New("package path escapes extension root")
		}
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetModTime(packageTimestamp)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		input, err := os.Open(filepath.Join(source, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(entry, input)
		closeErr := input.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return output.Close()
}
