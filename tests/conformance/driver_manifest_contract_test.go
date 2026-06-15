package conformance_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDriverManifestsRequirePublishedRoutes(t *testing.T) {
	doc, err := readContract(contractHostRoot(t))
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range driverManifestPaths(sourceRoot(t)) {
		item := readDriverManifest(t, path)
		for _, route := range item.Compatibility.RequiredRoutes {
			if routePublished(doc, route) {
				continue
			}
			t.Fatalf("%s requires unpublished route %s %s", path, route.Method, route.Path)
		}
	}
}

func TestDriverManifestPathsIgnoreAbsentDriverRoots(t *testing.T) {
	root := t.TempDir()
	writeManifestFixture(t, root, "drivers/manual/internal/install/driver_manifest.json")

	paths := driverManifestPaths(root)

	if len(paths) != 1 || paths[0] != "drivers/manual/internal/install/driver_manifest.json" {
		t.Fatalf("driver manifest paths = %v, want only manual manifest", paths)
	}
}

type driverManifest struct {
	Compatibility driverCompatibility `json:"compatibility"`
}

type driverCompatibility struct {
	RequiredRoutes []driverRoute         `json:"required_routes"`
	InstallRecord  installRecordContract `json:"install_record"`
}

type driverRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

func readDriverManifest(t *testing.T, path string) driverManifest {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(sourceRoot(t), filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	var item driverManifest
	if err := json.Unmarshal(content, &item); err != nil {
		t.Fatal(err)
	}
	return item
}

func routePublished(doc document, route driverRoute) bool {
	methods, ok := doc.Paths[route.Path]
	if !ok {
		return false
	}
	_, ok = methods[strings.ToLower(route.Method)]
	return ok
}

func driverManifestPaths(root string) []string {
	var paths []string
	for _, path := range candidateDriverManifestPaths() {
		if rootFileExists(root, path) {
			paths = append(paths, path)
		}
	}
	return paths
}

func candidateDriverManifestPaths() []string {
	return []string{
		"drivers/codex-app-server/internal/install/driver_manifest.json",
		"drivers/manual/internal/install/driver_manifest.json",
	}
}

func writeManifestFixture(t *testing.T, root string, path string) {
	t.Helper()

	fullPath := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sourceRoot(t *testing.T) string {
	t.Helper()

	working, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return findRoot(t, working)
}

func findRoot(t *testing.T, start string) string {
	t.Helper()

	current := start
	for {
		if rootFileExists(current, "go.mod") && rootFileExists(current, "quality/boundary-manifest.json") {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("source root not found")
		}
		current = parent
	}
}

func rootFileExists(root string, path string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	return err == nil
}
