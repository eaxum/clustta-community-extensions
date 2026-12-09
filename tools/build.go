package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	manifestFileName          = "manifest.json"
	metadataFileSuffix        = ".metadata.json"
	packageFileSuffix         = ".clx"
	signatureFileSuffix       = ".sig"
	signatureAlgorithmEd25519 = "ed25519"
	defaultSigningKeyID       = "eaxum-extensions-2026"
	defaultSourceDir          = "extensions"
	defaultOutputDir          = "dist"
	defaultGitHubRepo         = "eaxum/clustta-community-extensions"
	defaultPublisherName      = "Community"
	registrySchemaVersion     = 1
	statusActive              = "active"
	statusDeprecated          = "deprecated"
	statusRevoked             = "revoked"
	outputDirPermission       = 0o755
	outputFilePermission      = 0o644
	semVerCorePartCount       = 3
)

var packageTimestamp = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

type buildConfig struct {
	source        string
	out           string
	extension     string
	repo          string
	metadata      bool
	registryPath  string
	mergeMetadata string
	overridesPath string
	publishedAt   string
	keygen        bool
	signKeyEnv    string
	keyID         string
}

type manifest struct {
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Version               string `json:"version"`
	MinimumClusttaVersion string `json:"minimumClusttaVersion"`
	Entrypoint            string `json:"entrypoint"`
	Description           string `json:"description"`
	Developer             string `json:"developer"`
	Maintainer            string `json:"maintainer"`
}

type publisher struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type versionEntry struct {
	Version               string `json:"version"`
	MinimumClusttaVersion string `json:"minimumClusttaVersion"`
	DownloadURL           string `json:"downloadUrl"`
	PackageSHA256         string `json:"packageSha256"`
	ContentSHA256         string `json:"contentSha256"`
	PublishedAt           string `json:"publishedAt"`
	Status                string `json:"status"`
	Reason                string `json:"reason,omitempty"`
	ReplacementVersion    string `json:"replacementVersion,omitempty"`
}

type extensionMetadata struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Publisher   publisher    `json:"publisher"`
	Version     versionEntry `json:"version"`
}

type registryExtension struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Publisher   publisher      `json:"publisher"`
	Versions    []versionEntry `json:"versions"`
}

type registryDocument struct {
	SchemaVersion int                 `json:"schemaVersion"`
	GeneratedAt   string              `json:"generatedAt"`
	Extensions    []registryExtension `json:"extensions"`
}

type overridesDocument struct {
	Versions []versionOverride `json:"versions"`
}

type versionOverride struct {
	ID                 string `json:"id"`
	Version            string `json:"version"`
	Status             string `json:"status"`
	Reason             string `json:"reason,omitempty"`
	ReplacementVersion string `json:"replacementVersion,omitempty"`
}

type registrySignature struct {
	SchemaVersion int    `json:"schemaVersion"`
	Algorithm     string `json:"algorithm"`
	KeyID         string `json:"keyId"`
	SignedAt      string `json:"signedAt"`
	PayloadSHA256 string `json:"payloadSha256"`
	Signature     string `json:"signature"`
}

func main() {
	cfg := parseFlags()
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func parseFlags() buildConfig {
	cfg := buildConfig{}
	flag.StringVar(&cfg.source, "source", defaultSourceDir, "source extensions root directory")
	flag.StringVar(&cfg.out, "out", defaultOutputDir, "destination directory for built packages")
	flag.StringVar(&cfg.extension, "extension", "", "build only the named extension directory")
	flag.StringVar(&cfg.repo, "repo", defaultGitHubRepo, "GitHub repository owner/name for download URLs")
	flag.BoolVar(&cfg.metadata, "metadata", false, "write .metadata.json sidecars alongside .clx packages")
	flag.StringVar(&cfg.registryPath, "registry", "", "write an RFC 038 registry.json file to this path")
	flag.StringVar(&cfg.mergeMetadata, "merge-metadata", "", "directory of *.metadata.json files to merge into -registry")
	flag.StringVar(&cfg.overridesPath, "overrides", "", "optional path to registry/overrides.json")
	flag.StringVar(&cfg.publishedAt, "published-at", "", "RFC3339 UTC timestamp for generated metadata")
	flag.BoolVar(&cfg.keygen, "keygen", false, "generate an Ed25519 registry signing keypair and exit")
	flag.StringVar(&cfg.signKeyEnv, "sign-key-env", "", "environment variable holding base64 Ed25519 private key")
	flag.StringVar(&cfg.keyID, "key-id", defaultSigningKeyID, "key identifier recorded in registry.json.sig")
	flag.Parse()
	return cfg
}

func run(cfg buildConfig) error {
	if cfg.keygen {
		return printKeyPair(cfg.keyID)
	}
	timestamp, err := resolveTimestamp(cfg.publishedAt)
	if err != nil {
		return err
	}

	var items []extensionMetadata
	if cfg.mergeMetadata != "" {
		if cfg.registryPath == "" {
			return errors.New("-registry is required when -merge-metadata is set")
		}
		items, err = loadMetadataDir(cfg.mergeMetadata)
		if err != nil {
			return err
		}
	} else {
		items, err = buildTargets(cfg, timestamp)
		if err != nil {
			return err
		}
	}

	if cfg.registryPath == "" {
		return nil
	}

	overrides, err := loadOverrides(cfg.overridesPath)
	if err != nil {
		return err
	}
	doc := buildRegistryDocument(items, overrides, timestamp)
	if err := writeJSONFile(cfg.registryPath, doc); err != nil {
		return err
	}
	if cfg.signKeyEnv == "" {
		return nil
	}
	encodedKey := strings.TrimSpace(os.Getenv(cfg.signKeyEnv))
	if encodedKey == "" {
		return fmt.Errorf("signing key environment variable %s is empty", cfg.signKeyEnv)
	}
	return signRegistryFile(cfg.registryPath, encodedKey, cfg.keyID, timestamp)
}

func resolveTimestamp(raw string) (string, error) {
	if raw == "" {
		return time.Now().UTC().Format(time.RFC3339), nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "", fmt.Errorf("invalid -published-at timestamp: %w", err)
	}
	return parsed.UTC().Format(time.RFC3339), nil
}

func buildTargets(cfg buildConfig, timestamp string) ([]extensionMetadata, error) {
	if err := os.MkdirAll(cfg.out, outputDirPermission); err != nil {
		return nil, err
	}

	if cfg.extension != "" {
		targetDir := filepath.Join(cfg.source, cfg.extension)
		item, err := buildExtensionPackage(targetDir, cfg.out, cfg.repo, timestamp, cfg.metadata)
		if err != nil {
			return nil, fmt.Errorf("build %s: %w", cfg.extension, err)
		}
		return []extensionMetadata{item}, nil
	}

	entries, err := os.ReadDir(cfg.source)
	if err != nil {
		return nil, err
	}

	items := []extensionMetadata{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		targetDir := filepath.Join(cfg.source, entry.Name())
		item, err := buildExtensionPackage(targetDir, cfg.out, cfg.repo, timestamp, cfg.metadata)
		if err != nil {
			return nil, fmt.Errorf("build %s: %w", entry.Name(), err)
		}
		items = append(items, item)
	}
	return items, nil
}

// buildAll builds every extension under sourceRoot into destinationRoot.
func buildAll(sourceRoot, destinationRoot string) error {
	_, err := buildTargets(buildConfig{
		source: sourceRoot,
		out:    destinationRoot,
		repo:   defaultGitHubRepo,
	}, time.Now().UTC().Format(time.RFC3339))
	return err
}

func buildExtensionPackage(
	source string,
	destinationRoot string,
	repo string,
	publishedAt string,
	writeMetadata bool,
) (extensionMetadata, error) {
	manifestData, err := os.ReadFile(filepath.Join(source, manifestFileName))
	if err != nil {
		return extensionMetadata{}, err
	}

	metadata := manifest{}
	if err := json.Unmarshal(manifestData, &metadata); err != nil {
		return extensionMetadata{}, fmt.Errorf("invalid manifest: %w", err)
	}
	if metadata.ID == "" || metadata.Version == "" || metadata.Entrypoint == "" {
		return extensionMetadata{}, errors.New("manifest id, version, and entrypoint are required")
	}
	if _, err := os.Stat(filepath.Join(source, filepath.FromSlash(metadata.Entrypoint))); err != nil {
		return extensionMetadata{}, fmt.Errorf("entrypoint is missing: %w", err)
	}

	files, err := extensionFiles(source)
	if err != nil {
		return extensionMetadata{}, err
	}

	packageName := metadata.ID + "-" + metadata.Version + packageFileSuffix
	packagePath := filepath.Join(destinationRoot, packageName)
	if err := writePackage(source, packagePath, files); err != nil {
		return extensionMetadata{}, err
	}

	packageDigest, err := fileSHA256(packagePath)
	if err != nil {
		return extensionMetadata{}, err
	}
	contentDigest, err := contentSHA256(source, files)
	if err != nil {
		return extensionMetadata{}, err
	}

	pub := resolvePublisher(metadata)
	tag := metadata.ID + "-" + metadata.Version
	item := extensionMetadata{
		ID:          metadata.ID,
		Name:        fallbackString(metadata.Name, metadata.ID),
		Description: metadata.Description,
		Publisher:   pub,
		Version: versionEntry{
			Version:               metadata.Version,
			MinimumClusttaVersion: metadata.MinimumClusttaVersion,
			DownloadURL:           fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", repo, tag, packageName),
			PackageSHA256:         packageDigest,
			ContentSHA256:         contentDigest,
			PublishedAt:           publishedAt,
			Status:                statusActive,
		},
	}

	if writeMetadata {
		sidecarName := metadata.ID + "-" + metadata.Version + metadataFileSuffix
		if err := writeJSONFile(filepath.Join(destinationRoot, sidecarName), item); err != nil {
			return extensionMetadata{}, err
		}
	}
	return item, nil
}

func resolvePublisher(metadata manifest) publisher {
	name := fallbackString(metadata.Maintainer, fallbackString(metadata.Developer, defaultPublisherName))
	return publisher{
		ID:   slugify(name),
		Name: name,
	}
}

func fallbackString(primary, fallback string) string {
	trimmed := strings.TrimSpace(primary)
	if trimmed != "" {
		return trimmed
	}
	return fallback
}

func slugify(value string) string {
	var builder strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
			lastHyphen = false
			continue
		}
		if !lastHyphen && builder.Len() > 0 {
			builder.WriteByte('-')
			lastHyphen = true
		}
	}
	return strings.Trim(builder.String(), "-")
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

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func contentSHA256(source string, files []string) (string, error) {
	outer := sha256.New()
	for _, name := range files {
		fileDigest, err := fileSHA256(filepath.Join(source, filepath.FromSlash(name)))
		if err != nil {
			return "", err
		}
		if _, err := fmt.Fprintf(outer, "%s\n%s\n", name, fileDigest); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(outer.Sum(nil)), nil
}

func loadMetadataDir(dir string) ([]extensionMetadata, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	items := []extensionMetadata{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), metadataFileSuffix) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		item := extensionMetadata{}
		if err := json.Unmarshal(data, &item); err != nil {
			return nil, fmt.Errorf("invalid metadata %s: %w", entry.Name(), err)
		}
		if item.ID == "" || item.Version.Version == "" {
			return nil, fmt.Errorf("metadata %s is missing extension id or version", entry.Name())
		}
		items = append(items, item)
	}
	return items, nil
}

func loadOverrides(path string) (map[string]versionOverride, error) {
	result := map[string]versionOverride{}
	if path == "" {
		return result, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc := overridesDocument{}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("invalid overrides file: %w", err)
	}
	for _, entry := range doc.Versions {
		if entry.ID == "" || entry.Version == "" {
			return nil, errors.New("override entry requires id and version")
		}
		if !isValidVersionStatus(entry.Status) {
			return nil, fmt.Errorf("invalid override status %q for %s %s", entry.Status, entry.ID, entry.Version)
		}
		result[overrideKey(entry.ID, entry.Version)] = entry
	}
	return result, nil
}

func isValidVersionStatus(status string) bool {
	return status == statusActive || status == statusDeprecated || status == statusRevoked
}

func overrideKey(id, version string) string {
	return id + "@" + version
}

func buildRegistryDocument(
	items []extensionMetadata,
	overrides map[string]versionOverride,
	generatedAt string,
) registryDocument {
	grouped := map[string]*registryExtension{}
	for _, item := range items {
		ver := item.Version
		if ver.Status == "" {
			ver.Status = statusActive
		}
		if override, ok := overrides[overrideKey(item.ID, ver.Version)]; ok {
			ver.Status = override.Status
			ver.Reason = override.Reason
			ver.ReplacementVersion = override.ReplacementVersion
		}

		ext, exists := grouped[item.ID]
		if !exists {
			grouped[item.ID] = &registryExtension{
				ID:          item.ID,
				Name:        item.Name,
				Description: item.Description,
				Publisher:   item.Publisher,
				Versions:    []versionEntry{ver},
			}
			continue
		}
		ext.Versions = append(ext.Versions, ver)
		if compareSemVer(ver.Version, ext.Versions[0].Version) > 0 {
			ext.Name = item.Name
			ext.Description = item.Description
			ext.Publisher = item.Publisher
		}
	}

	extensions := make([]registryExtension, 0, len(grouped))
	for _, ext := range grouped {
		sort.Slice(ext.Versions, func(i, j int) bool {
			return compareSemVer(ext.Versions[i].Version, ext.Versions[j].Version) > 0
		})
		extensions = append(extensions, *ext)
	}
	sort.Slice(extensions, func(i, j int) bool {
		return extensions[i].ID < extensions[j].ID
	})

	return registryDocument{
		SchemaVersion: registrySchemaVersion,
		GeneratedAt:   generatedAt,
		Extensions:    extensions,
	}
}

type parsedSemVer struct {
	core       [semVerCorePartCount]int
	prerelease []string
	valid      bool
}

func parseSemVer(raw string) parsedSemVer {
	clean := strings.SplitN(raw, "+", 2)[0]
	coreAndPre := strings.SplitN(clean, "-", 2)
	parts := strings.Split(coreAndPre[0], ".")
	if len(parts) != semVerCorePartCount {
		return parsedSemVer{}
	}
	result := parsedSemVer{valid: true}
	for i, part := range parts {
		num, err := strconv.Atoi(part)
		if err != nil || num < 0 {
			return parsedSemVer{}
		}
		result.core[i] = num
	}
	if len(coreAndPre) == 2 && coreAndPre[1] != "" {
		result.prerelease = strings.Split(coreAndPre[1], ".")
	}
	return result
}

func compareSemVer(left, right string) int {
	a := parseSemVer(left)
	b := parseSemVer(right)
	if !a.valid || !b.valid {
		return strings.Compare(left, right)
	}
	for i := 0; i < semVerCorePartCount; i++ {
		if a.core[i] != b.core[i] {
			if a.core[i] > b.core[i] {
				return 1
			}
			return -1
		}
	}
	if len(a.prerelease) == 0 && len(b.prerelease) == 0 {
		return 0
	}
	if len(a.prerelease) == 0 {
		return 1
	}
	if len(b.prerelease) == 0 {
		return -1
	}
	return comparePrerelease(a.prerelease, b.prerelease)
}

func comparePrerelease(a, b []string) int {
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for i := 0; i < limit; i++ {
		if a[i] == b[i] {
			continue
		}
		numA, errA := strconv.Atoi(a[i])
		numB, errB := strconv.Atoi(b[i])
		if errA == nil && errB == nil {
			if numA > numB {
				return 1
			}
			return -1
		}
		if errA == nil {
			return -1
		}
		if errB == nil {
			return 1
		}
		return strings.Compare(a[i], b[i])
	}
	if len(a) > len(b) {
		return 1
	}
	if len(a) < len(b) {
		return -1
	}
	return 0
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), outputDirPermission); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return os.WriteFile(path, encoded, outputFilePermission)
}

func printKeyPair(keyID string) error {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	fmt.Printf("KEY_ID=%s\n", fallbackString(keyID, defaultSigningKeyID))
	fmt.Printf("REGISTRY_SIGNING_KEY=%s\n", base64.StdEncoding.EncodeToString(privateKey.Seed()))
	fmt.Printf("REGISTRY_PUBLIC_KEY=%s\n", base64.StdEncoding.EncodeToString(publicKey))
	return nil
}

func signRegistryFile(registryPath, encodedKey, keyID, signedAt string) error {
	privateKey, err := decodePrivateKey(encodedKey)
	if err != nil {
		return err
	}
	payload, err := os.ReadFile(registryPath)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(payload)
	sig := ed25519.Sign(privateKey, payload)
	envelope := registrySignature{
		SchemaVersion: registrySchemaVersion,
		Algorithm:     signatureAlgorithmEd25519,
		KeyID:         fallbackString(keyID, defaultSigningKeyID),
		SignedAt:      signedAt,
		PayloadSHA256: hex.EncodeToString(digest[:]),
		Signature:     base64.StdEncoding.EncodeToString(sig),
	}
	return writeJSONFile(registryPath+signatureFileSuffix, envelope)
}

func decodePrivateKey(encoded string) (ed25519.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("decode signing key: %w", err)
	}
	switch len(raw) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(raw), nil
	default:
		return nil, fmt.Errorf("invalid Ed25519 signing key length %d", len(raw))
	}
}
