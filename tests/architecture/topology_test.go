package architecture

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCurrentTreeConforms(t *testing.T) {
	violations, err := check(sourceRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("expected current tree to conform, got %v", violations)
	}
}

func TestDeclaresPublicModulePath(t *testing.T) {
	const want = "github.com/pay-bye/agent-os-invocation"

	if !moduleMatches(filepath.Join(sourceRoot(t), "go.mod"), want) {
		t.Fatalf("module path does not match %q", want)
	}
}

func TestRejectsInvalidBoundaryManifest(t *testing.T) {
	root := fixture(t, map[string]string{
		"quality/boundary-manifest.json": `{"schema_version":2}`,
	})

	_, err := check(root)

	requireErrorContains(t, err, "boundary manifest invalid")
}

func TestRejectsMissingRequiredFile(t *testing.T) {
	root := fixture(t, nil)
	remove(t, root, "scripts/verify.sh")

	requireViolation(t, root, "required-file-missing", "scripts/verify.sh")
}

func TestRejectsUnauthorizedRoot(t *testing.T) {
	requireViolation(t, fixture(t, map[string]string{
		"scratch/file.txt": "temporary",
	}), "top-level-source-root-category-preservation", "scratch")
}

func TestIgnoresRepositoryStateDirectory(t *testing.T) {
	root := fixture(t, map[string]string{
		".git/HEAD": "ref: refs/heads/main\n",
	})

	violations, err := check(root)

	if err != nil {
		t.Fatal(err)
	}
	requireNoViolation(t, violations, "top-level-source-root-category-preservation", ".git")
}

func TestUnitGateRunsSelectedDriverGates(t *testing.T) {
	root := minimalGateRoot(t)
	writeExecutable(t, root, "drivers/codex-app-server/scripts/verify.sh", `#!/usr/bin/env bash
echo first-selected-driver-gate
`)
	writeExecutable(t, root, "drivers/manual/scripts/verify.sh", `#!/usr/bin/env bash
echo second-selected-driver-gate
`)

	output, err := runGateFrom(t, root, "--unit")

	if err != nil {
		t.Fatalf("expected selected driver gates to pass: %v\n%s", err, output)
	}
	requireContains(t, output, "first-selected-driver-gate")
	requireContains(t, output, "second-selected-driver-gate")
}

func TestUnitGateAllowsAbsentSelectedDriverRoots(t *testing.T) {
	root := minimalGateRoot(t)

	output, err := runGateFrom(t, root, "--unit")

	if err != nil {
		t.Fatalf("expected unit gate to pass without concrete driver roots: %v\n%s", err, output)
	}
}

func TestUnitGateFailsWhenAnySelectedDriverGateFails(t *testing.T) {
	root := minimalGateRoot(t)
	writeExecutable(t, root, "drivers/codex-app-server/scripts/verify.sh", `#!/usr/bin/env bash
echo first-selected-driver-gate
`)
	writeExecutable(t, root, "drivers/manual/scripts/verify.sh", `#!/usr/bin/env bash
echo second-selected-driver-gate
exit 17
`)

	output, err := runGateFrom(t, root, "--unit")

	requireCommandFailure(t, err)
	requireContains(t, output, "first-selected-driver-gate")
	requireContains(t, output, "second-selected-driver-gate")
}

func TestRejectsEmptyPlaceholderDirectory(t *testing.T) {
	root := fixture(t, nil)
	makeDirectory(t, root, "internal/empty")

	requireViolation(t, root, "empty-placeholder-directory", "internal/empty")
}

func TestRejectsGitkeepPlaceholder(t *testing.T) {
	requireViolation(t, fixture(t, map[string]string{
		"internal/work/.gitkeep": "",
	}), "gitkeep-file-present", "internal/work/.gitkeep")
}

func TestRejectsProductionPackageMissingManifestRow(t *testing.T) {
	requireViolation(t, fixture(t, map[string]string{
		"internal/ledger/entry.go": "package ledger",
	}), "package-without-manifest", "internal/ledger")
}

func TestRejectsProductionPackageMissingCoverageRow(t *testing.T) {
	root := fixture(t, map[string]string{
		"internal/ledger/entry.go": "package ledger",
		"quality/boundary-manifest.json": manifestWithPackages(t, []string{
			"internal/ledger",
		}),
	})

	requireViolation(t, root, "coverage-baseline-missing", "internal/ledger")
}

func TestUnknownGateModeFailsClosed(t *testing.T) {
	output, err := runGate(t, "--mystery")

	requireCommandFailure(t, err)
	requireContains(t, output, "unknown mode: --mystery")
}

func TestIntegrationGateFailsClosed(t *testing.T) {
	output, err := runGate(t, "--integration")

	requireCommandFailure(t, err)
	requireContains(t, output, "integration gate is not specified")
}

type manifest struct {
	SchemaVersion           int                  `json:"schema_version"`
	RequiredFiles           []string             `json:"required_files"`
	AllowedTopLevelRoots    topLevelRule         `json:"allowed_top_level_roots"`
	ProductionPackages      []string             `json:"production_packages"`
	BlockedPaths            []pathRule           `json:"blocked_paths"`
	SelectedDriverRoots     selectedDriverRule   `json:"selected_driver_roots"`
	ForbiddenImportPrefixes []importPrefixRule   `json:"forbidden_import_prefixes"`
	ContractHost            contractHostRule     `json:"contract_host"`
	Proof                   proofRule            `json:"proof"`
	Coverage                coverageBaselineRule `json:"coverage"`
}

type topLevelRule struct {
	Rule    string   `json:"rule"`
	Names   []string `json:"names"`
	Message string   `json:"message"`
}

type pathRule struct {
	Rule     string   `json:"rule"`
	Patterns []string `json:"patterns"`
	Message  string   `json:"message"`
}

type importPrefixRule struct {
	Rule     string   `json:"rule"`
	Prefixes []string `json:"prefixes"`
	Message  string   `json:"message"`
}

type selectedDriverRule struct {
	Rule    string   `json:"rule"`
	Roots   []string `json:"roots"`
	Message string   `json:"message"`
}

type contractHostRule struct {
	BlockedScaffold         scaffoldRule       `json:"blocked_scaffold"`
	ForbiddenImportPrefixes []importPrefixRule `json:"forbidden_import_prefixes"`
}

type proofRule struct {
	Roots              []string       `json:"roots"`
	ExemptRoots        []string       `json:"exempt_roots"`
	RootRule           namedRule      `json:"root_rule"`
	FileRule           namedRule      `json:"file_rule"`
	ImportRule         namedRule      `json:"import_rule"`
	AllowedImports     []string       `json:"allowed_imports"`
	ForbiddenSelectors []selectorRule `json:"forbidden_selectors"`
}

type namedRule struct {
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type selectorRule struct {
	Rule      string   `json:"rule"`
	Selectors []string `json:"selectors"`
	Message   string   `json:"message"`
}

type scaffoldRule struct {
	Rule        string   `json:"rule"`
	Module      string   `json:"module"`
	MarkerFiles []string `json:"marker_files"`
	Message     string   `json:"message"`
}

type coverageBaselineRule struct {
	BaselineFile string `json:"baseline_file"`
	Header       string `json:"header"`
}

type violation struct {
	Rule    string
	Path    string
	Message string
}

func (v violation) String() string {
	return fmt.Sprintf("rule=%s path=%s message=%s", v.Rule, v.Path, v.Message)
}

func check(root string) ([]violation, error) {
	item, err := loadManifest(root)
	if err != nil {
		return nil, err
	}
	sourceViolations, err := scan(root, item)
	if err != nil {
		return nil, err
	}
	hostViolations, err := scanContractHost(root, item.ContractHost)
	if err != nil {
		return nil, err
	}
	return append(sourceViolations, hostViolations...), nil
}

func loadManifest(root string) (manifest, error) {
	file, err := os.Open(filepath.Join(root, "quality", "boundary-manifest.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return manifest{}, errors.New("boundary manifest missing")
		}
		return manifest{}, err
	}
	defer file.Close()

	var item manifest
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&item); err != nil {
		return manifest{}, fmt.Errorf("boundary manifest invalid: %w", err)
	}
	return item, validateManifest(item)
}

func validateManifest(item manifest) error {
	if item.SchemaVersion != 1 {
		return fmt.Errorf("boundary manifest invalid: unsupported schema_version %d", item.SchemaVersion)
	}
	if len(item.RequiredFiles) == 0 || item.AllowedTopLevelRoots.Rule == "" {
		return errors.New("boundary manifest invalid: required rule data is missing")
	}
	if item.SelectedDriverRoots.Rule == "" || len(item.SelectedDriverRoots.Roots) == 0 {
		return errors.New("boundary manifest invalid: selected driver rule is missing")
	}
	if item.ContractHost.BlockedScaffold.Rule == "" || item.ContractHost.BlockedScaffold.Module == "" {
		return errors.New("boundary manifest invalid: contract host scaffold rule is missing")
	}
	if !proofRuleComplete(item.Proof) {
		return errors.New("boundary manifest invalid: proof rule data is missing")
	}
	if item.Coverage.BaselineFile == "" || item.Coverage.Header == "" {
		return errors.New("boundary manifest invalid: coverage baseline rule is missing")
	}
	return nil
}

func proofRuleComplete(item proofRule) bool {
	return len(item.Roots) > 0 &&
		item.RootRule.Rule != "" &&
		item.FileRule.Rule != "" &&
		item.ImportRule.Rule != "" &&
		len(item.AllowedImports) > 0 &&
		len(item.ForbiddenSelectors) > 0
}

func scan(root string, item manifest) ([]violation, error) {
	state := newScanState()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && ignoredDirectory(relativePath(root, path)) {
			return filepath.SkipDir
		}
		return state.visit(root, item, path, entry)
	})
	if err != nil {
		return nil, err
	}
	return state.result(root, item)
}

func ignoredDirectory(path string) bool {
	return path == ".git"
}

func scanContractHost(root string, item contractHostRule) ([]violation, error) {
	hostRoot, err := contractHostRoot(root)
	if err != nil {
		if errors.Is(err, errContractHostMissing) {
			return []violation{missingContractHostViolation()}, nil
		}
		return nil, err
	}

	scan := contractHostScan{root: hostRoot, rule: item}
	var violations []violation
	err = filepath.WalkDir(hostRoot, func(path string, entry os.DirEntry, err error) error {
		items, err := scan.entryViolations(path, entry, err)
		if err != nil {
			return err
		}
		violations = append(violations, items...)
		return nil
	})
	return violations, err
}

var errContractHostMissing = errors.New("contract host root missing")

type contractHostScan struct {
	root string
	rule contractHostRule
}

func (s contractHostScan) entryViolations(path string, entry os.DirEntry, err error) ([]violation, error) {
	if err != nil {
		return nil, err
	}
	relative := relativePath(s.root, path)
	if relative == "." {
		return nil, nil
	}
	if entry.IsDir() {
		return contractHostScaffoldViolations(s.root, relative, s.rule.BlockedScaffold), nil
	}
	if !strings.HasSuffix(relative, ".go") {
		return nil, nil
	}
	items, err := importViolations(path, relative, s.rule.ForbiddenImportPrefixes)
	return items, err
}

func missingContractHostViolation() violation {
	return violation{
		Rule:    "contract-host-root-missing",
		Path:    ".",
		Message: "contract host root is required for boundary verification",
	}
}

func contractHostScaffoldViolations(root string, path string, rule scaffoldRule) []violation {
	if !sourceScaffoldAt(root, path, rule) {
		return nil
	}
	return []violation{{
		Rule:    rule.Rule,
		Path:    path,
		Message: rule.Message,
	}}
}

func sourceScaffoldAt(root string, path string, rule scaffoldRule) bool {
	fullPath := filepath.Join(root, filepath.FromSlash(path))
	if !moduleMatches(filepath.Join(fullPath, "go.mod"), rule.Module) {
		return false
	}
	for _, marker := range rule.MarkerFiles {
		if !rootFileExists(fullPath, marker) {
			return false
		}
	}
	return true
}

func moduleMatches(path string, name string) bool {
	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(content), "\n") {
		if strings.TrimSpace(line) == "module "+name {
			return true
		}
	}
	return false
}

func contractHostRoot(root string) (string, error) {
	hostRoot, supplied := os.LookupEnv("CONTRACT_HOST_ROOT")
	if supplied {
		if strings.TrimSpace(hostRoot) == "" {
			return "", errContractHostMissing
		}
		return filepath.Clean(hostRoot), nil
	}

	matches, err := matchingSiblingRoots(root)
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "", errContractHostMissing
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("contract host root ambiguous: %v", matches)
	}
	return matches[0], nil
}

func matchingSiblingRoots(root string) ([]string, error) {
	var matches []string
	entries, err := os.ReadDir(filepath.Dir(root))
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		path := filepath.Join(filepath.Dir(root), entry.Name())
		if !entry.IsDir() || samePath(path, root) {
			continue
		}
		if contractHostMarkerExists(path) {
			matches = append(matches, path)
		}
	}
	return matches, nil
}

func samePath(left string, right string) bool {
	return filepath.Clean(left) == filepath.Clean(right)
}

func contractHostMarkerExists(root string) bool {
	return rootFileExists(root, "contracts/invocation/v1.openapi.yaml")
}

func createContractHost(t *testing.T, root string) {
	t.Helper()

	hostRoot := filepath.Join(filepath.Dir(root), "host")
	writeFile(t, hostRoot, "contracts/invocation/v1.openapi.yaml", "")
	t.Setenv("CONTRACT_HOST_ROOT", hostRoot)
}

func findContractHostRoot(t *testing.T, root string) string {
	t.Helper()

	hostRoot, err := contractHostRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	return hostRoot
}

func fixtureWithContractHostFiles(t *testing.T, files map[string]string) string {
	t.Helper()

	root := fixture(t, nil)
	hostRoot := findContractHostRoot(t, root)
	for path, content := range files {
		writeFile(t, hostRoot, path, content)
	}
	return root
}

func copyFile(t *testing.T, sourceRoot string, root string, path string) {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(sourceRoot, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, path, string(content))
}

type scanState struct {
	violations     []violation
	topLevelSeen   map[string]bool
	driverSeen     map[string]bool
	directories    map[string]bool
	childCounts    map[string]int
	sourcePackages map[string]bool
}

func newScanState() *scanState {
	return &scanState{
		topLevelSeen:   map[string]bool{},
		driverSeen:     map[string]bool{},
		directories:    map[string]bool{".": true},
		childCounts:    map[string]int{},
		sourcePackages: map[string]bool{},
	}
}

func (s *scanState) visit(root string, item manifest, path string, entry os.DirEntry) error {
	relative := relativePath(root, path)
	if relative == "." {
		return nil
	}
	s.track(relative, entry)
	s.recordTopLevelViolation(item, relative)
	s.recordDriverViolation(item.SelectedDriverRoots, relative)
	s.recordPathViolations(item.BlockedPaths, relative)
	if entry.IsDir() {
		return nil
	}
	if productionFile(relative) {
		s.sourcePackages[packagePath(relative)] = true
	}
	if strings.HasSuffix(relative, ".go") {
		if err := s.recordProofViolations(root, item.Proof, relative); err != nil {
			return err
		}
		return s.recordImportViolations(root, item, relative)
	}
	return nil
}

func (s *scanState) track(path string, entry os.DirEntry) {
	parent := filepath.ToSlash(filepath.Dir(path))
	s.childCounts[parent]++
	if entry.IsDir() {
		s.directories[path] = true
	}
}

func (s *scanState) recordTopLevelViolation(item manifest, path string) {
	top := firstSegment(path)
	if s.topLevelSeen[top] {
		return
	}
	s.topLevelSeen[top] = true
	if slices.Contains(item.AllowedTopLevelRoots.Names, top) {
		return
	}
	s.violations = append(s.violations, violation{
		Rule:    item.AllowedTopLevelRoots.Rule,
		Path:    top,
		Message: item.AllowedTopLevelRoots.Message,
	})
}

func (s *scanState) recordDriverViolation(rule selectedDriverRule, path string) {
	if path == "drivers" || !strings.HasPrefix(path, "drivers/") {
		return
	}
	root := firstSegments(path, 2)
	if slices.Contains(rule.Roots, root) || s.driverSeen[root] {
		return
	}
	s.driverSeen[root] = true
	s.violations = append(s.violations, violation{
		Rule:    rule.Rule,
		Path:    root,
		Message: rule.Message,
	})
}

func (s *scanState) recordPathViolations(rules []pathRule, path string) {
	for _, rule := range rules {
		if pathMatches(rule.Patterns, path) {
			s.violations = append(s.violations, violation{
				Rule:    rule.Rule,
				Path:    path,
				Message: rule.Message,
			})
		}
	}
}

func (s *scanState) recordProofViolations(root string, rule proofRule, path string) error {
	if pathInRoots(path, rule.ExemptRoots) {
		return nil
	}
	if pathInRoots(path, rule.Roots) {
		return s.recordProofFileViolations(root, rule, path)
	}
	s.violations = append(s.violations, violation{
		Rule:    rule.RootRule.Rule,
		Path:    path,
		Message: rule.RootRule.Message,
	})
	return nil
}

func (s *scanState) recordProofFileViolations(root string, rule proofRule, path string) error {
	if !strings.HasSuffix(path, "_test.go") {
		s.violations = append(s.violations, violation{
			Rule:    rule.FileRule.Rule,
			Path:    path,
			Message: rule.FileRule.Message,
		})
	}
	imports, err := proofImportViolations(filepath.Join(root, filepath.FromSlash(path)), path, rule)
	if err != nil {
		return err
	}
	selectors, err := proofSelectorViolations(filepath.Join(root, filepath.FromSlash(path)), path, rule.ForbiddenSelectors)
	if err != nil {
		return err
	}
	s.violations = append(s.violations, imports...)
	s.violations = append(s.violations, selectors...)
	return nil
}

func (s *scanState) result(root string, item manifest) ([]violation, error) {
	s.recordRequiredFileViolations(root, item.RequiredFiles)
	s.recordEmptyDirectoryViolations()
	s.recordPackageViolations(item)
	items, err := driverSourceViolations(root, item.SelectedDriverRoots)
	if err != nil {
		return nil, err
	}
	s.violations = append(s.violations, items...)
	if err := s.recordCoverageViolations(root, item); err != nil {
		return nil, err
	}
	return s.violations, nil
}

func (s *scanState) recordRequiredFileViolations(root string, files []string) {
	for _, file := range files {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err == nil {
			continue
		}
		s.violations = append(s.violations, violation{
			Rule:    "required-file-missing",
			Path:    file,
			Message: "required scaffold file is missing",
		})
	}
}

func (s *scanState) recordEmptyDirectoryViolations() {
	for path := range s.directories {
		if path == "." || s.childCounts[path] > 0 {
			continue
		}
		s.violations = append(s.violations, violation{
			Rule:    "empty-placeholder-directory",
			Path:    path,
			Message: "empty directories are not accepted",
		})
	}
}

func (s *scanState) recordPackageViolations(item manifest) {
	for path := range s.sourcePackages {
		if slices.Contains(item.ProductionPackages, path) {
			continue
		}
		s.violations = append(s.violations, violation{
			Rule:    "package-without-manifest",
			Path:    path,
			Message: "production package must appear in boundary manifest",
		})
	}
}

func (s *scanState) recordCoverageViolations(root string, item manifest) error {
	rows, err := coverageRows(root, item.Coverage)
	if err != nil {
		return err
	}
	for _, path := range item.ProductionPackages {
		if rows[path] {
			continue
		}
		s.violations = append(s.violations, violation{
			Rule:    "coverage-baseline-missing",
			Path:    path,
			Message: "production package must appear in coverage baseline",
		})
	}
	return nil
}

func coverageRows(root string, rule coverageBaselineRule) (map[string]bool, error) {
	file, err := os.Open(filepath.Join(root, filepath.FromSlash(rule.BaselineFile)))
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.Comma = '\t'
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("coverage baseline invalid: %w", err)
	}
	if strings.Join(header, "\t") != rule.Header {
		return nil, errors.New("coverage baseline invalid: header mismatch")
	}
	return readCoverageRows(reader)
}

func readCoverageRows(reader *csv.Reader) (map[string]bool, error) {
	rows := map[string]bool{}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, fmt.Errorf("coverage baseline invalid: %w", err)
		}
		if len(record) != 2 || record[0] == "" || record[1] == "" {
			return nil, errors.New("coverage baseline invalid: expected package and floor")
		}
		rows[record[0]] = true
	}
}

func pathMatches(patterns []string, path string) bool {
	for _, pattern := range patterns {
		if pathMatchesPattern(pattern, path) {
			return true
		}
	}
	return false
}

func pathMatchesPattern(pattern string, path string) bool {
	if pattern == "**/.gitkeep" {
		return filepath.Base(path) == ".gitkeep"
	}
	if strings.HasPrefix(pattern, "**/") && strings.HasSuffix(pattern, "/**") {
		return pathContainsSubpath(path, strings.TrimSuffix(strings.TrimPrefix(pattern, "**/"), "/**"))
	}
	if strings.HasSuffix(pattern, "/**") {
		return strings.HasPrefix(path, strings.TrimSuffix(pattern, "**"))
	}
	return false
}

func pathContainsSubpath(path string, subpath string) bool {
	return path == subpath ||
		strings.HasPrefix(path, subpath+"/") ||
		strings.Contains(path, "/"+subpath+"/")
}

func pathInRoots(path string, roots []string) bool {
	for _, root := range roots {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

func productionFile(path string) bool {
	return strings.HasPrefix(path, "internal/") &&
		strings.HasSuffix(path, ".go") &&
		!strings.HasSuffix(path, "_test.go")
}

func packagePath(path string) string {
	return filepath.ToSlash(filepath.Dir(path))
}

func firstSegment(path string) string {
	before, _, found := strings.Cut(path, "/")
	if found {
		return before
	}
	return path
}

func firstSegments(path string, count int) string {
	parts := strings.Split(path, "/")
	if len(parts) < count {
		return path
	}
	return strings.Join(parts[:count], "/")
}

func relativePath(root string, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(relative)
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

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "source")
	source := sourceRoot(t)
	for _, path := range loadCurrentManifest(t).RequiredFiles {
		copyFile(t, source, root, path)
	}
	createContractHost(t, root)
	for path, content := range files {
		writeFile(t, root, path, content)
	}
	return root
}

func writeFile(t *testing.T, root string, path string, content string) {
	t.Helper()

	fullPath := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeExecutable(t *testing.T, root string, path string, content string) {
	t.Helper()

	fullPath := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fullPath, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func makeDirectory(t *testing.T, root string, path string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(path)), 0o755); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, root string, path string) {
	t.Helper()

	if err := os.Remove(filepath.Join(root, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
}

func loadCurrentManifest(t *testing.T) manifest {
	t.Helper()

	item, err := loadManifest(sourceRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func requireViolation(t *testing.T, root string, rule string, path string) violation {
	t.Helper()

	violations, err := check(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range violations {
		if item.Rule == rule && item.Path == path {
			return item
		}
	}
	t.Fatalf("expected violation rule=%s path=%s, got %v", rule, path, violations)
	return violation{}
}

func requireNoViolation(t *testing.T, violations []violation, rule string, path string) {
	t.Helper()

	for _, item := range violations {
		if item.Rule == rule && item.Path == path {
			t.Fatalf("expected no violation rule=%s path=%s, got %v", rule, path, violations)
		}
	}
}

func requireErrorContains(t *testing.T, err error, expected string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), expected) {
		t.Fatalf("expected error containing %q, got %v", expected, err)
	}
}

func requireContains(t *testing.T, content string, expected string) {
	t.Helper()

	if !strings.Contains(content, expected) {
		t.Fatalf("expected output containing %q, got %s", expected, content)
	}
}

func requireCommandFailure(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("expected command failure")
	}
}

func runGate(t *testing.T, args ...string) (string, error) {
	t.Helper()

	return runGateFrom(t, sourceRoot(t), args...)
}

func runGateFrom(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()

	command := exec.Command("bash", append([]string{"./scripts/verify.sh"}, args...)...)
	command.Dir = root
	command.Env = append(os.Environ(), "CONTRACT_HOST_ROOT="+contractHostFor(root))
	output, err := command.CombinedOutput()
	return string(output), err
}

func minimalGateRoot(t *testing.T) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "source")
	copyFile(t, sourceRoot(t), root, "scripts/verify.sh")
	copyFile(t, sourceRoot(t), root, "scripts/verify/lib.sh")
	copyFile(t, sourceRoot(t), root, "scripts/verify/root.sh")
	copyFile(t, sourceRoot(t), root, "scripts/verify/drivers.sh")
	copyFile(t, sourceRoot(t), root, "quality/boundary-manifest.json")
	writeFile(t, root, "go.mod", "module github.com/pay-bye/agent-os-invocation\n\ngo 1.26.4\n")
	writeFile(t, root, "tests/architecture/topology_test.go", `package architecture

import "testing"

func TestPass(t *testing.T) {
}
`)
	writeFile(t, root, proofPath, `package conformance

import "testing"

func TestPass(t *testing.T) {
}
`)
	writeFile(t, contractHostFor(root), "contracts/invocation/v1.openapi.yaml", "openapi: 3.1.0\n")
	return root
}

func contractHostFor(root string) string {
	return filepath.Join(filepath.Dir(root), "host")
}

func manifestWithPackages(t *testing.T, paths []string) string {
	t.Helper()

	item := loadCurrentManifest(t)
	item.ProductionPackages = paths
	content, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(content) + "\n"
}
