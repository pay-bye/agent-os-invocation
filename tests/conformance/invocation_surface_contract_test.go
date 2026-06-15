package conformance_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestConsumesPublishedContract(t *testing.T) {
	attempts, err := commandAttempts(contractHostRoot(t))
	if err != nil {
		t.Fatal(err)
	}

	requireAttempts(t, attempts, expectedAttempts())
}

func TestRejectsMissingOperation(t *testing.T) {
	root := temporaryHost(t)
	removeOperation(t, root, "/claim")

	_, err := commandAttempts(root)

	requireErrorContains(t, err, "missing operation claim")
}

func TestRejectsMissingSchemaReference(t *testing.T) {
	root := temporaryHost(t)
	replaceRequestRef(t, root, "/submit", "./commands/missing.request.schema.json")

	_, err := commandAttempts(root)

	requireErrorContains(t, err, "schema ref ./commands/missing.request.schema.json")
}

func TestRejectsSchemaReferenceOutsideSchemas(t *testing.T) {
	root := temporaryHost(t)
	replaceRequestRef(t, root, "/submit", "../outside.schema.json")

	_, err := commandAttempts(root)

	requireErrorContains(t, err, "outside contract schemas")
}

func TestRejectsNormalizedSchemaReferenceEscape(t *testing.T) {
	root := temporaryHost(t)
	replaceRequestRef(t, root, "/submit", "./commands/../v1.openapi.yaml")

	_, err := commandAttempts(root)

	requireErrorContains(t, err, "outside contract schemas")
}

type document struct {
	Paths map[string]methods `yaml:"paths"`
}

type methods map[string]operation

type operation struct {
	ID        string              `yaml:"operationId"`
	Request   request             `yaml:"requestBody"`
	Responses map[string]response `yaml:"responses"`
}

type request struct {
	Content map[string]media `yaml:"content"`
}

type response struct {
	Ref     string           `yaml:"$ref"`
	Content map[string]media `yaml:"content"`
}

type media struct {
	Schema schemaRef `yaml:"schema"`
}

type schemaRef struct {
	Value string `yaml:"$ref"`
}

type operationSpec struct {
	id     string
	route  string
	method string
}

type attempt struct {
	id         string
	method     string
	route      string
	requestRef string
	successRef string
	errorRefs  []string
}

func commandAttempts(root string) ([]attempt, error) {
	doc, err := readContract(root)
	if err != nil {
		return nil, err
	}
	return buildAttempts(root, doc)
}

func buildAttempts(root string, doc document) ([]attempt, error) {
	attempts := make([]attempt, 0, len(commandOperations()))
	for _, item := range commandOperations() {
		next, err := commandAttempt(root, doc, item)
		if err != nil {
			return nil, err
		}
		attempts = append(attempts, next)
	}
	return attempts, nil
}

func commandAttempt(root string, doc document, item operationSpec) (attempt, error) {
	operation, err := contractOperation(doc, item)
	if err != nil {
		return attempt{}, err
	}
	requestRef, err := mediaSchemaRef(operation.Request.Content)
	if err != nil {
		return attempt{}, err
	}
	if err := requireSchema(root, requestRef); err != nil {
		return attempt{}, err
	}
	successRef, errorRefs, err := responseRefs(root, operation.Responses)
	if err != nil {
		return attempt{}, err
	}
	return attemptFor(item, requestRef, successRef, errorRefs), nil
}

func contractOperation(doc document, item operationSpec) (operation, error) {
	next, ok := doc.Paths[item.route][item.method]
	if !ok {
		return operation{}, fmt.Errorf("missing operation %s", item.id)
	}
	if next.ID != item.id {
		return operation{}, fmt.Errorf("operation %s has id %s", item.route, next.ID)
	}
	return next, nil
}

func responseRefs(root string, responses map[string]response) (string, []string, error) {
	var successRef string
	var errorRefs []string
	for _, code := range responseCodes(responses) {
		if responses[code].Ref != "" {
			continue
		}
		next, err := mediaSchemaRef(responses[code].Content)
		if err != nil {
			return "", nil, err
		}
		if err := requireSchema(root, next); err != nil {
			return "", nil, err
		}
		successRef, errorRefs = recordResponseRef(code, next, successRef, errorRefs)
	}
	if successRef == "" {
		return "", nil, fmt.Errorf("success response missing")
	}
	return successRef, errorRefs, nil
}

func recordResponseRef(code string, ref string, successRef string, errorRefs []string) (string, []string) {
	if code == "200" {
		return ref, errorRefs
	}
	return successRef, appendUnique(errorRefs, ref)
}

func responseCodes(responses map[string]response) []string {
	codes := make([]string, 0, len(responses))
	for code := range responses {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func mediaSchemaRef(content map[string]media) (string, error) {
	item, ok := content["application/json"]
	if !ok {
		return "", fmt.Errorf("application/json content missing")
	}
	if item.Schema.Value == "" {
		return "", fmt.Errorf("schema ref missing")
	}
	return item.Schema.Value, nil
}

func requireSchema(root string, ref string) error {
	path, err := schemaPath(root, ref)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("schema ref %s unresolved: %w", ref, err)
	}
	defer file.Close()

	var content map[string]any
	if err := json.NewDecoder(file).Decode(&content); err != nil {
		return fmt.Errorf("schema ref %s invalid: %w", ref, err)
	}
	if len(content) == 0 {
		return fmt.Errorf("schema ref %s empty", ref)
	}
	return nil
}

func schemaPath(root string, ref string) (string, error) {
	clean, err := cleanSchemaPath(ref)
	if err != nil {
		return "", fmt.Errorf("schema ref %s outside contract schemas", ref)
	}
	return filepath.Join(root, "contracts", "invocation", filepath.FromSlash(clean)), nil
}

func cleanSchemaPath(ref string) (string, error) {
	if !strings.HasPrefix(ref, "./") {
		return "", fmt.Errorf("relative schema ref required")
	}
	clean := path.Clean(strings.TrimPrefix(ref, "./"))
	if strings.HasPrefix(clean, "../") || path.IsAbs(clean) || !hasSchemaFamily(clean) {
		return "", fmt.Errorf("schema family required")
	}
	return clean, nil
}

func hasSchemaFamily(clean string) bool {
	for _, family := range schemaFamilies() {
		if strings.HasPrefix(clean, family+"/") {
			return true
		}
	}
	return false
}

func schemaFamilies() []string {
	return []string{"commands", "compatibility", "errors", "instructions", "operations", "probes"}
}

func readContract(root string) (document, error) {
	content, err := os.ReadFile(contractPath(root))
	if err != nil {
		return document{}, err
	}
	var doc document
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return document{}, err
	}
	if len(doc.Paths) == 0 {
		return document{}, fmt.Errorf("contract paths missing")
	}
	return doc, nil
}

func writeContract(root string, doc document) error {
	content, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(contractPath(root), content, 0o644)
}

func contractPath(root string) string {
	return filepath.Join(root, "contracts", "invocation", "v1.openapi.yaml")
}

func commandOperations() []operationSpec {
	return []operationSpec{
		{id: "submit", route: "/submit", method: "post"},
		{id: "claim", route: "/claim", method: "post"},
		{id: "ack", route: "/ack", method: "post"},
		{id: "nack", route: "/nack", method: "post"},
		{id: "extend", route: "/extend", method: "post"},
		{id: "heartbeat", route: "/heartbeat", method: "post"},
	}
}

func expectedAttempts() []attempt {
	attempts := make([]attempt, 0, len(commandOperations()))
	for _, item := range commandOperations() {
		attempts = append(attempts, attemptFor(
			item,
			"./commands/"+item.id+".request.schema.json",
			"./commands/"+item.id+".response.schema.json",
			[]string{"./errors/error.response.schema.json"},
		))
	}
	return attempts
}

func attemptFor(item operationSpec, requestRef string, successRef string, errorRefs []string) attempt {
	return attempt{
		id:         item.id,
		method:     item.method,
		route:      item.route,
		requestRef: requestRef,
		successRef: successRef,
		errorRefs:  errorRefs,
	}
}

func contractHostRoot(t *testing.T) string {
	t.Helper()

	root := strings.TrimSpace(os.Getenv("CONTRACT_HOST_ROOT"))
	if root == "" {
		t.Fatal("CONTRACT_HOST_ROOT is required")
	}
	return root
}

func temporaryHost(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	source := filepath.Join(contractHostRoot(t), "contracts", "invocation")
	target := filepath.Join(root, "contracts", "invocation")
	if err := copyTree(source, target); err != nil {
		t.Fatal(err)
	}
	return root
}

func copyTree(source string, target string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		return copyTreeEntry(path, filepath.Join(target, relative), entry)
	})
}

func copyTreeEntry(source string, target string, entry os.DirEntry) error {
	if entry.IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	content, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	return os.WriteFile(target, content, 0o644)
}

func removeOperation(t *testing.T, root string, route string) {
	t.Helper()

	doc, err := readContract(root)
	if err != nil {
		t.Fatal(err)
	}
	delete(doc.Paths, route)
	if err := writeContract(root, doc); err != nil {
		t.Fatal(err)
	}
}

func replaceRequestRef(t *testing.T, root string, route string, ref string) {
	t.Helper()

	doc, err := readContract(root)
	if err != nil {
		t.Fatal(err)
	}
	methods := doc.Paths[route]
	operation := methods["post"]
	media := operation.Request.Content["application/json"]
	media.Schema.Value = ref
	operation.Request.Content["application/json"] = media
	methods["post"] = operation
	doc.Paths[route] = methods
	if err := writeContract(root, doc); err != nil {
		t.Fatal(err)
	}
}

func appendUnique(values []string, next string) []string {
	for _, value := range values {
		if value == next {
			return values
		}
	}
	return append(values, next)
}

func requireAttempts(t *testing.T, actual []attempt, expected []attempt) {
	t.Helper()

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("expected attempts %#v, got %#v", expected, actual)
	}
}

func requireErrorContains(t *testing.T, err error, expected string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), expected) {
		t.Fatalf("expected error containing %q, got %v", expected, err)
	}
}
