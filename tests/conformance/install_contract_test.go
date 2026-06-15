package conformance_test

import "testing"

func TestDriverInstallRecordVersionsAreReadable(t *testing.T) {
	for _, path := range driverManifestPaths(sourceRoot(t)) {
		record := readDriverManifest(t, path).Compatibility.InstallRecord
		if record.MinimumReadableVersion < 1 {
			t.Fatalf("%s minimum readable version = %d, want positive", path, record.MinimumReadableVersion)
		}
		if record.CurrentVersion < record.MinimumReadableVersion {
			t.Fatalf("%s current version = %d before minimum readable %d",
				path,
				record.CurrentVersion,
				record.MinimumReadableVersion,
			)
		}
	}
}

type installRecordContract struct {
	CurrentVersion         int `json:"current_version"`
	MinimumReadableVersion int `json:"minimum_readable_version"`
}
