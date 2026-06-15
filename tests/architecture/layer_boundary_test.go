package architecture

import "testing"

func TestRejectsLocalContractCopy(t *testing.T) {
	requireViolation(t, fixture(t, map[string]string{
		"contracts/invocation/v1.openapi.yaml": "openapi: 3.1.0",
	}), "local-contract-copy", "contracts/invocation/v1.openapi.yaml")
}

func TestRejectsNestedLocalContractCopy(t *testing.T) {
	path := "tests/conformance/testdata/contracts/invocation/v1.openapi.yaml"

	requireViolation(t, fixture(t, map[string]string{
		path: "openapi: 3.1.0",
	}), "local-contract-copy", path)
}

func TestRejectsSourceScaffoldUnderContractHost(t *testing.T) {
	requireViolation(t, fixtureWithContractHostFiles(t, map[string]string{
		"internal/misplaced/go.mod":                         "module github.com/pay-bye/agent-os-invocation",
		"internal/misplaced/scripts/verify.sh":              "",
		"internal/misplaced/quality/boundary-manifest.json": "{}",
		"internal/misplaced/quality/coverage-baseline.tsv":  "package\tfloor\n",
		"internal/misplaced/docs/foundation.md":             "# Foundation\n",
	}), "contract-host-source-scaffold", "internal/misplaced")
}

func TestRejectsProofFileOutsideDeclaredRoot(t *testing.T) {
	path := "tests/side/invocation_surface_contract_test.go"

	requireViolation(t, fixture(t, map[string]string{
		path: "package side_test",
	}), "proof-root-undeclared", path)
}

func TestRejectsGoProofFileOutsideDeclaredRoot(t *testing.T) {
	path := "tests/side/proof.go"

	requireViolation(t, fixture(t, map[string]string{
		path: `package side

import "os"

func use() {
	_ = os.ErrNotExist
}
`,
	}), "proof-root-undeclared", path)
}

func TestRejectsInternalProofFileOutsideDeclaredRoot(t *testing.T) {
	path := "internal/proof/proof_test.go"

	requireViolation(t, fixture(t, map[string]string{
		path: `package proof

import "syscall"

func use() {
	_ = syscall.Exec
}
`,
	}), "proof-root-undeclared", path)
}

func TestRejectsProofFileThatIsNotTestSource(t *testing.T) {
	path := "tests/conformance/contract.go"

	requireViolation(t, fixture(t, map[string]string{
		path: "package conformance",
	}), "proof-file-not-test", path)
}

func TestArchitectureTestsAreExemptFromProofRoot(t *testing.T) {
	root := fixture(t, map[string]string{
		"tests/architecture/extra_test.go": "package architecture",
	})

	violations, err := check(root)
	if err != nil {
		t.Fatal(err)
	}
	requireNoViolation(t, violations, "proof-root-undeclared", "tests/architecture/extra_test.go")
}
