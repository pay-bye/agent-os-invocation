package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const proofPath = "tests/conformance/invocation_surface_contract_test.go"

func TestRejectsContractHostInternalImport(t *testing.T) {
	requireViolation(t, fixture(t, map[string]string{
		"internal/relay/relay.go": `package relay

import "github.com/pay-bye/agent-os/internal/kernel"

func Invoke() {
	_ = kernel.Command{}
}
`,
	}), "contract-host-internal-import", "internal/relay/relay.go")
}

func TestRejectsContractHostImportingSourceRoot(t *testing.T) {
	requireViolation(t, fixtureWithContractHostFiles(t, map[string]string{
		"internal/kernel/use_invocation.go": `package kernel

import "github.com/pay-bye/agent-os-invocation/internal/relay"

func use() {
	relay.Invoke()
}
`,
	}), "contract-host-imports-source", "internal/kernel/use_invocation.go")
}

func TestRejectsProofImportsOutsideAllowlist(t *testing.T) {
	for _, importPath := range []string{
		"syscall",
		"github.com/lib/pq",
		"github.com/acme/socket",
	} {
		requireViolation(t, fixture(t, map[string]string{
			proofPath: proofWithImport(importPath),
		}), "proof-import-not-allowlisted", proofPath)
	}
}

func TestRejectsProofProcessStart(t *testing.T) {
	requireViolation(t, fixture(t, map[string]string{
		proofPath: `package conformance_test

import "os"

func start() {
	_, _ = os.StartProcess("x01", nil, nil)
}
`,
	}), "proof-process-call", proofPath)
}

func TestRejectsProofDotImportProcessStart(t *testing.T) {
	requireViolation(t, fixture(t, map[string]string{
		proofPath: `package conformance_test

import . "os"

func start() {
	_, _ = StartProcess("x01", nil, nil)
}
`,
	}), "proof-import-not-allowlisted", proofPath)
}

func (s *scanState) recordImportViolations(root string, item manifest, path string) error {
	violations, err := importViolations(
		filepath.Join(root, filepath.FromSlash(path)),
		path,
		item.ForbiddenImportPrefixes,
	)
	if err != nil {
		return err
	}
	s.violations = append(s.violations, violations...)
	return nil
}

func importViolations(path string, reportPath string, rules []importPrefixRule) ([]violation, error) {
	var violations []violation
	imports, err := imports(path)
	if err != nil {
		return nil, err
	}
	for _, value := range imports {
		violations = append(violations, matchingImportViolations(value, reportPath, rules)...)
	}
	return violations, nil
}

func matchingImportViolations(value string, path string, rules []importPrefixRule) []violation {
	var violations []violation
	for _, rule := range rules {
		if importMatchesRule(value, rule.Prefixes) {
			violations = append(violations, violation{
				Rule:    rule.Rule,
				Path:    path,
				Message: rule.Message,
			})
		}
	}
	return violations
}

func imports(path string) ([]string, error) {
	items, err := importedPackages(path)
	if err != nil {
		return nil, err
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		values = append(values, item.path)
	}
	return values, nil
}

type importedPackage struct {
	path string
	name string
}

func importedPackages(path string) ([]importedPackage, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	items := make([]importedPackage, 0, len(file.Imports))
	for _, item := range file.Imports {
		value, err := strconv.Unquote(item.Path.Value)
		if err != nil {
			return nil, err
		}
		items = append(items, importedPackage{
			path: value,
			name: importName(item, value),
		})
	}
	return items, nil
}

func importMatchesRule(value string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool {
		return value == prefix || strings.HasSuffix(prefix, "/") && strings.HasPrefix(value, prefix)
	})
}

func proofImportViolations(path string, reportPath string, rule proofRule) ([]violation, error) {
	items, err := importedPackages(path)
	if err != nil {
		return nil, err
	}
	var violations []violation
	for _, item := range items {
		if proofImportAllowed(item, rule.AllowedImports) {
			continue
		}
		violations = append(violations, violation{
			Rule:    rule.ImportRule.Rule,
			Path:    reportPath,
			Message: rule.ImportRule.Message,
		})
	}
	return violations, nil
}

func proofImportAllowed(item importedPackage, allowed []string) bool {
	return item.name != "." &&
		item.name != "_" &&
		slices.Contains(allowed, item.path)
}

func proofSelectorViolations(path string, reportPath string, rules []selectorRule) ([]violation, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	imports, err := importNames(file)
	if err != nil {
		return nil, err
	}
	return forbiddenSelectorViolations(file, imports, reportPath, rules), nil
}

func forbiddenSelectorViolations(
	file *ast.File,
	imports map[string]string,
	reportPath string,
	rules []selectorRule,
) []violation {
	var violations []violation
	ast.Inspect(file, func(node ast.Node) bool {
		value, ok := importedSelector(node, imports)
		if !ok {
			return true
		}
		violations = append(violations, matchingSelectorViolations(value, reportPath, rules)...)
		return true
	})
	return violations
}

func importedSelector(node ast.Node, imports map[string]string) (string, bool) {
	selector, ok := node.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	name, ok := selector.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	importPath, ok := imports[name.Name]
	if !ok {
		return "", false
	}
	return importPath + "." + selector.Sel.Name, true
}

func matchingSelectorViolations(value string, path string, rules []selectorRule) []violation {
	var violations []violation
	for _, rule := range rules {
		if slices.Contains(rule.Selectors, value) {
			violations = append(violations, violation{
				Rule:    rule.Rule,
				Path:    path,
				Message: rule.Message,
			})
		}
	}
	return violations
}

func importNames(file *ast.File) (map[string]string, error) {
	names := map[string]string{}
	for _, item := range file.Imports {
		value, err := strconv.Unquote(item.Path.Value)
		if err != nil {
			return nil, err
		}
		names[importName(item, value)] = value
	}
	return names, nil
}

func importName(item *ast.ImportSpec, value string) string {
	if item.Name != nil {
		return item.Name.Name
	}
	name := value
	if index := strings.LastIndex(value, "/"); index >= 0 {
		name = value[index+1:]
	}
	if index := strings.Index(name, "."); index >= 0 {
		return name[:index]
	}
	return name
}

func proofWithImport(path string) string {
	return `package conformance_test

import "` + path + `"

func use() {
}
`
}
