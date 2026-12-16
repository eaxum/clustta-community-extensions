package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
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
		item := readExtensionManifest(t, id)
		packagePath := filepath.Join(destination, id+"-"+item.Version+packageFileSuffix)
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

func TestBuildSingleExtensionWithMetadataIsDeterministic(t *testing.T) {
	outA := t.TempDir()
	outB := t.TempDir()
	timestamp := "2026-12-09T12:00:00Z"

	cfgA := buildConfig{
		source:      filepath.Join("..", "extensions"),
		out:         outA,
		extension:   "stairway",
		repo:        "eaxum/clustta-community-extensions",
		metadata:    true,
		publishedAt: timestamp,
	}
	if err := run(cfgA); err != nil {
		t.Fatal(err)
	}

	cfgB := cfgA
	cfgB.out = outB
	if err := run(cfgB); err != nil {
		t.Fatal(err)
	}

	stairway := readExtensionManifest(t, "stairway")
	metaFile := "stairway-" + stairway.Version + metadataFileSuffix
	metaA := readMetadataFile(t, filepath.Join(outA, metaFile))
	metaB := readMetadataFile(t, filepath.Join(outB, metaFile))

	if metaA.ID != "stairway" || metaA.Publisher.ID != "eaxum" || metaA.Publisher.Name != "Eaxum" {
		t.Fatalf("unexpected extension metadata: %#v", metaA)
	}
	if metaA.Version.Version != stairway.Version {
		t.Fatalf("unexpected version: got %q, want %q", metaA.Version.Version, stairway.Version)
	}
	if metaA.Version.PackageSHA256 == "" || metaA.Version.ContentSHA256 == "" {
		t.Fatalf("expected non-empty digests: %#v", metaA.Version)
	}
	if metaA.Version.PackageSHA256 != metaB.Version.PackageSHA256 {
		t.Fatalf("packageSha256 is not deterministic: %s vs %s", metaA.Version.PackageSHA256, metaB.Version.PackageSHA256)
	}
	if metaA.Version.ContentSHA256 != metaB.Version.ContentSHA256 {
		t.Fatalf("contentSha256 is not deterministic: %s vs %s", metaA.Version.ContentSHA256, metaB.Version.ContentSHA256)
	}
	wantURL := fmt.Sprintf("https://github.com/eaxum/clustta-community-extensions/releases/download/stairway-%s/stairway-%s.clx", stairway.Version, stairway.Version)
	if metaA.Version.DownloadURL != wantURL {
		t.Fatalf("unexpected downloadUrl: got %q, want %q", metaA.Version.DownloadURL, wantURL)
	}
}

func TestMergeMetadataSortsAndAppliesOverrides(t *testing.T) {
	metadataDir := t.TempDir()
	registryPath := filepath.Join(t.TempDir(), "registry.json")
	overridesPath := filepath.Join(t.TempDir(), "overrides.json")

	fixtures := []struct {
		file string
		item extensionMetadata
	}{
		{
			file: "stairway-1.2.0.metadata.json",
			item: extensionMetadata{
				ID:        "stairway",
				Name:      "Stairway",
				Publisher: publisher{ID: "eaxum", Name: "Eaxum"},
				Version: versionEntry{
					Version:               "1.2.0",
					MinimumClusttaVersion: "0.4.43",
					DownloadURL:           "https://example.com/stairway-1.2.0.clx",
					PackageSHA256:         "aaa",
					ContentSHA256:         "bbb",
					PublishedAt:           "2026-12-01T00:00:00Z",
					Status:                statusActive,
				},
			},
		},
		{
			file: "stairway-1.4.0.metadata.json",
			item: extensionMetadata{
				ID:        "stairway",
				Name:      "Stairway",
				Publisher: publisher{ID: "eaxum", Name: "Eaxum"},
				Version: versionEntry{
					Version:               "1.4.0",
					MinimumClusttaVersion: "0.4.43",
					DownloadURL:           "https://example.com/stairway-1.4.0.clx",
					PackageSHA256:         "ccc",
					ContentSHA256:         "ddd",
					PublishedAt:           "2026-12-09T00:00:00Z",
					Status:                statusActive,
				},
			},
		},
		{
			file: "ayon-1.0.0.metadata.json",
			item: extensionMetadata{
				ID:        "ayon",
				Name:      "AYON",
				Publisher: publisher{ID: "eaxum", Name: "Eaxum"},
				Version: versionEntry{
					Version:               "1.0.0",
					MinimumClusttaVersion: "0.4.43",
					DownloadURL:           "https://example.com/ayon-1.0.0.clx",
					PackageSHA256:         "eee",
					ContentSHA256:         "fff",
					PublishedAt:           "2026-12-01T00:00:00Z",
					Status:                statusActive,
				},
			},
		},
	}

	for _, fixture := range fixtures {
		if err := writeJSONFile(filepath.Join(metadataDir, fixture.file), fixture.item); err != nil {
			t.Fatal(err)
		}
	}

	overrides := overridesDocument{
		Versions: []versionOverride{
			{
				ID:                 "stairway",
				Version:            "1.2.0",
				Status:             statusRevoked,
				Reason:             "Superseded due to scene pagination fix",
				ReplacementVersion: "1.4.0",
			},
		},
	}
	if err := writeJSONFile(overridesPath, overrides); err != nil {
		t.Fatal(err)
	}

	cfg := buildConfig{
		mergeMetadata: metadataDir,
		registryPath:  registryPath,
		overridesPath: overridesPath,
		publishedAt:   "2026-12-09T12:00:00Z",
	}
	if err := run(cfg); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	doc := registryDocument{}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}

	if doc.SchemaVersion != 1 || len(doc.Extensions) != 2 {
		t.Fatalf("unexpected registry document: %#v", doc)
	}
	if doc.Extensions[0].ID != "ayon" || doc.Extensions[1].ID != "stairway" {
		t.Fatalf("extensions not sorted by id: %#v", doc.Extensions)
	}
	stairwayVersions := doc.Extensions[1].Versions
	if len(stairwayVersions) != 2 || stairwayVersions[0].Version != "1.4.0" || stairwayVersions[1].Version != "1.2.0" {
		t.Fatalf("versions not sorted descending: %#v", stairwayVersions)
	}
	if stairwayVersions[1].Status != statusRevoked || stairwayVersions[1].ReplacementVersion != "1.4.0" {
		t.Fatalf("override not applied: %#v", stairwayVersions[1])
	}
}

func TestSignRegistryProducesVerifiableSignature(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	registryPath := filepath.Join(t.TempDir(), "registry.json")
	doc := registryDocument{
		SchemaVersion: registrySchemaVersion,
		GeneratedAt:   "2026-12-09T12:00:00Z",
		Extensions:    []registryExtension{},
	}
	if err := writeJSONFile(registryPath, doc); err != nil {
		t.Fatal(err)
	}

	seedB64 := base64.StdEncoding.EncodeToString(privateKey.Seed())
	if err := signRegistryFile(registryPath, seedB64, "test-key", "2026-12-09T12:00:00Z"); err != nil {
		t.Fatal(err)
	}

	payload, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	sigData, err := os.ReadFile(registryPath + signatureFileSuffix)
	if err != nil {
		t.Fatal(err)
	}
	sig := registrySignature{}
	if err := json.Unmarshal(sigData, &sig); err != nil {
		t.Fatal(err)
	}
	if sig.KeyID != "test-key" || sig.Algorithm != signatureAlgorithmEd25519 {
		t.Fatalf("unexpected signature metadata: %#v", sig)
	}
	rawSig, err := base64.StdEncoding.DecodeString(sig.Signature)
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(publicKey, payload, rawSig) {
		t.Fatal("expected signature to verify against exact registry bytes")
	}
	tampered := append([]byte(nil), payload...)
	tampered[0] = ' '
	if ed25519.Verify(publicKey, tampered, rawSig) {
		t.Fatal("expected signature verification to fail on modified payload")
	}
}

func readExtensionManifest(t *testing.T, extensionID string) manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "extensions", extensionID, manifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	item := manifest{}
	if err := json.Unmarshal(data, &item); err != nil {
		t.Fatal(err)
	}
	if item.ID != extensionID || item.Version == "" {
		t.Fatalf("unexpected manifest for %s: %#v", extensionID, item)
	}
	return item
}

func readMetadataFile(t *testing.T, path string) extensionMetadata {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	item := extensionMetadata{}
	if err := json.Unmarshal(data, &item); err != nil {
		t.Fatal(err)
	}
	return item
}
