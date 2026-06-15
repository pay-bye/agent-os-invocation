package architecture

import (
	"path/filepath"
	"testing"
)

func TestAllowsSelectedDriverRoot(t *testing.T) {
	for _, path := range []string{
		"drivers/codex-app-server/main.go",
		"drivers/manual/main.go",
	} {
		t.Run(path, func(t *testing.T) {
			violations, err := check(fixture(t, map[string]string{
				path: "package main",
			}))
			if err != nil {
				t.Fatal(err)
			}

			requireNoViolation(t, violations, "unselected-driver-root", packagePath(path))
			requireNoViolation(t, violations, "proof-root-undeclared", path)
		})
	}
}

func TestRejectsUnselectedDriverRoots(t *testing.T) {
	for _, path := range driverRootFixtures() {
		requireViolation(t, fixture(t, map[string]string{
			path: "package main",
		}), "unselected-driver-root", firstSegments(path, 2))
	}
}

func TestDriverPathMessageUsesSelectedRootWording(t *testing.T) {
	path := driverRootPath("delta")

	violation := requireViolation(t, fixture(t, map[string]string{
		path: "package main",
	}), "unselected-driver-root", firstSegments(path, 2))

	if violation.Message != "only selected driver roots are accepted" {
		t.Fatalf("expected local driver-selection message, got %q", violation.Message)
	}
}

func driverRootFixtures() []string {
	return []string{
		driverRootPath("alpha"),
		driverRootPath("beta"),
		driverRootPath("gamma"),
	}
}

func driverRootPath(name string) string {
	return filepath.ToSlash(filepath.Join("drivers", name, "main.go"))
}
