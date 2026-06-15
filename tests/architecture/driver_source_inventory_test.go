package architecture

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRejectsSelectedDriverSourceWithoutInventoryOwner(t *testing.T) {
	root := fixture(t, nil)
	writeFile(t, root, "drivers/manual/quality/boundary-manifest.json", manualManifestWithInventory())
	writeFile(t, root, "drivers/manual/cmd/driver/main.go", "package main")
	writeFile(t, root, "drivers/manual/internal/status/x99.go", "package status")

	requireViolation(t, root, "driver-source-unowned", "drivers/manual/internal/status/x99.go")
}

func manualManifestWithInventory() string {
	return `{
  "schema_version": 1,
  "required_files": [
    "go.mod"
  ],
  "allowed_top_level_roots": [
    "cmd",
    "internal",
    "quality"
  ],
  "production_packages": [
    "cmd/driver"
  ],
  "source_inventory": [
    {
      "path": "cmd/driver",
      "responsibility": "command entry",
      "files": [
        "main.go"
      ]
    },
    {
      "path": "internal/status",
      "responsibility": "status output",
      "files": [
        "snapshot.go"
      ]
    }
  ]
}
`
}

type driverManifest struct {
	SourceInventory []inventoryOwner `json:"source_inventory"`
}

type inventoryOwner struct {
	Responsibility string   `json:"responsibility"`
	Path           string   `json:"path"`
	Files          []string `json:"files"`
}

func driverSourceViolations(root string, rule selectedDriverRule) ([]violation, error) {
	var violations []violation
	for _, selectedRoot := range rule.Roots {
		items, err := selectedDriverSourceViolations(root, selectedRoot)
		if err != nil {
			return nil, err
		}
		violations = append(violations, items...)
	}
	return violations, nil
}

func selectedDriverSourceViolations(root string, selectedRoot string) ([]violation, error) {
	driverRoot := filepath.Join(root, filepath.FromSlash(selectedRoot))
	if !rootFileExists(driverRoot, "quality/boundary-manifest.json") {
		return nil, nil
	}
	item, err := loadDriverManifest(driverRoot)
	if err != nil {
		return nil, err
	}
	return unownedDriverSourceViolations(driverRoot, selectedRoot, item.SourceInventory)
}

func loadDriverManifest(root string) (driverManifest, error) {
	content, err := os.ReadFile(filepath.Join(root, "quality", "boundary-manifest.json"))
	if err != nil {
		return driverManifest{}, err
	}
	var item driverManifest
	if err := json.Unmarshal(content, &item); err != nil {
		return driverManifest{}, fmt.Errorf("driver boundary manifest invalid: %w", err)
	}
	return item, nil
}

func unownedDriverSourceViolations(root string, selectedRoot string, owners []inventoryOwner) ([]violation, error) {
	var violations []violation
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative := relativePath(root, path)
		if !driverSourceRequiresOwner(relative) || ownedByDriverInventory(relative, owners) {
			return nil
		}
		violations = append(violations, violation{
			Rule:    "driver-source-unowned",
			Path:    filepath.ToSlash(filepath.Join(selectedRoot, relative)),
			Message: "driver source file must be owned by the driver manifest source inventory",
		})
		return nil
	})
	return violations, err
}

func driverSourceRequiresOwner(path string) bool {
	switch path {
	case "CODE_OF_CONDUCT.md",
		"CONTRIBUTING.md",
		"GOVERNANCE.md",
		"LICENSE",
		"README.md",
		"SECURITY.md",
		"go.mod",
		"go.sum":
		return false
	default:
		return true
	}
}

func ownedByDriverInventory(path string, owners []inventoryOwner) bool {
	for _, owner := range owners {
		if inventoryOwnerOwns(path, owner) {
			return true
		}
	}
	return false
}

func inventoryOwnerOwns(path string, owner inventoryOwner) bool {
	root := filepath.ToSlash(filepath.Clean(owner.Path))
	return root != "." && owner.Responsibility != "" && ownedFile(path, root, owner.Files)
}

func ownedFile(path string, root string, files []string) bool {
	for _, file := range files {
		if path == filepath.ToSlash(filepath.Join(root, filepath.FromSlash(file))) {
			return true
		}
	}
	return false
}
