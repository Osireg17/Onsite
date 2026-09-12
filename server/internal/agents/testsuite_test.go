package agents

import (
	"context"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/problems"
	"github.com/zendev-sh/goai"
)

var testSuiteInputFiles = []problems.ProblemFile{
	{Path: "main.py", Content: "def add(a, b):\n    return a + b\n", Role: problems.RoleSource},
	{Path: "README.md", Content: "# Spec\n\n`add(a, b)`\n", Role: problems.RoleSpec},
}

const validTestSuiteJSON = `{"files":[
	{"path":"test_main.py","content":"from main import add\n\ndef test_add():\n    assert add(1, 2) == 3\n","role":"test"}
],"method_tests":{"add":["test_main.py::test_add"]}}`

func TestGenerateTestSuite_SucceedsFirstTry(t *testing.T) {
	model := &fakeModel{responses: []string{validTestSuiteJSON}}

	result, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Files) != 3 {
		t.Fatalf("expected 3 files (2 input + 1 test), got %d", len(result.Files))
	}
	if len(result.MethodTests) != 1 || result.MethodTests["add"][0] != "test_main.py::test_add" {
		t.Fatalf("expected method_tests {add: [test_main.py::test_add]}, got %v", result.MethodTests)
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call, got %d", len(model.prompts))
	}

	prompt := model.prompts[0]
	if !strings.Contains(prompt, "main.py") {
		t.Fatalf("expected prompt to include the source file path, got %q", prompt)
	}
	if strings.Contains(prompt, "def add(a, b):") {
		t.Fatalf("expected prompt to omit source file content, got %q", prompt)
	}
	if !strings.Contains(prompt, "`add(a, b)`") {
		t.Fatalf("expected prompt to include the spec content, got %q", prompt)
	}
}

func TestGenerateTestSuite_IncludesExtraCoverageMethodsInPrompt(t *testing.T) {
	model := &fakeModel{responses: []string{validTestSuiteJSON}}

	if _, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, []string{"add"}); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	prompt := model.prompts[0]
	if !strings.Contains(prompt, "<extra-coverage-methods>\nadd\n</extra-coverage-methods>") {
		t.Fatalf("expected prompt to include the extra-coverage-methods section, got %q", prompt)
	}
}

func TestGenerateTestSuite_OmitsExtraCoverageMethodsSectionWhenEmpty(t *testing.T) {
	model := &fakeModel{responses: []string{validTestSuiteJSON}}

	if _, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	prompt := model.prompts[0]
	if strings.Contains(prompt, "extra-coverage-methods") {
		t.Fatalf("expected prompt to omit the extra-coverage-methods section when no methods changed, got %q", prompt)
	}
}

func TestGenerateTestSuite_SetsHighReasoningEffort(t *testing.T) {
	model := &fakeModel{responses: []string{validTestSuiteJSON}}

	if _, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(model.providerOptions) == 0 {
		t.Fatal("expected at least one call to capture provider options")
	}
	if got := model.providerOptions[0]["reasoning_effort"]; got != "high" {
		t.Fatalf("expected reasoning_effort %q regardless of difficulty (test-suite has no difficulty input), got %q", "high", got)
	}
}

func TestGenerateTestSuite_RetriesOnMissingTestFile(t *testing.T) {
	noTestJSON := `{"files":[{"path":"helpers.py","content":"pass\n","role":"source"}]}`

	model := &fakeModel{responses: []string{noTestJSON, validTestSuiteJSON}}

	result, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(result.Files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(result.Files))
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "did not satisfy the required shape") {
		t.Fatalf("expected retry prompt to include shape-repair instructions, got %q", model.prompts[1])
	}
}

func TestGenerateTestSuite_RetriesWhenMethodTestsOmitsGeneratedTest(t *testing.T) {
	incompleteJSON := `{"files":[
		{"path":"test_main.py","content":"def test_add():\n    pass\n\ndef test_add_default():\n    pass\n","role":"test"}
	],"method_tests":{"add":["test_main.py::test_add"]}}`

	model := &fakeModel{responses: []string{incompleteJSON, validTestSuiteJSON}}

	result, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err != nil {
		t.Fatalf("expected no error after mapping-repair retry, got %v", err)
	}
	if len(result.MethodTests["add"]) != 1 || result.MethodTests["add"][0] != "test_main.py::test_add" {
		t.Fatalf("expected repaired method_tests mapping, got %v", result.MethodTests)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "does not cover generated test") {
		t.Fatalf("expected retry prompt to identify the omitted generated test, got %q", model.prompts[1])
	}
}

func TestGenerateTestSuite_RetriesOnPathCollisionWithExisting(t *testing.T) {
	collidingJSON := `{"files":[{"path":"main.py","content":"# oops\n","role":"test"}]}`

	model := &fakeModel{responses: []string{collidingJSON, validTestSuiteJSON}}

	_, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "collides with an existing file") {
		t.Fatalf("expected retry prompt to mention the collision, got %q", model.prompts[1])
	}
}

func TestGenerateTestSuite_RetriesOnDuplicatePathAmongNewFiles(t *testing.T) {
	duplicateJSON := `{"files":[
		{"path":"test_main.py","content":"pass\n","role":"test"},
		{"path":"test_main.py","content":"pass\n","role":"test"}
	]}`

	model := &fakeModel{responses: []string{duplicateJSON, validTestSuiteJSON}}

	_, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
}

func TestGenerateTestSuite_RetriesOnNonTestRoleInResponse(t *testing.T) {
	extraSourceJSON := `{"files":[
		{"path":"test_main.py","content":"pass\n","role":"test"},
		{"path":"helpers.py","content":"def sneaky(): pass\n","role":"source"}
	]}`

	model := &fakeModel{responses: []string{extraSourceJSON, validTestSuiteJSON}}

	result, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err != nil {
		t.Fatalf("expected no error after shape-repair retry, got %v", err)
	}
	for _, f := range result.Files {
		if f.Path == "helpers.py" {
			t.Fatalf("expected the smuggled non-test file to be rejected, not appended: %#v", result.Files)
		}
	}
	if len(model.prompts) != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", len(model.prompts))
	}
	if !strings.Contains(model.prompts[1], "expected every file to have role") {
		t.Fatalf("expected retry prompt to explain the role violation, got %q", model.prompts[1])
	}
}

func TestGenerateTestSuite_GivesUpAfterMaxTestShapeRetries(t *testing.T) {
	noTestJSON := `{"files":[{"path":"helpers.py","content":"pass\n","role":"source"}]}`

	model := &fakeModel{responses: []string{noTestJSON}}

	_, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err == nil {
		t.Fatal("expected an error after exhausting shape retries, got nil")
	}
	if !strings.Contains(err.Error(), "gave up producing a valid test suite after 3 attempts") {
		t.Fatalf("expected exhaustion error message, got %q", err.Error())
	}
	if len(model.prompts) != maxTestShapeRetries {
		t.Fatalf("expected exactly %d calls, got %d", maxTestShapeRetries, len(model.prompts))
	}
}

func TestGenerateTestSuite_ErrorsOnMissingSpecFile(t *testing.T) {
	sourceOnly := []problems.ProblemFile{
		{Path: "main.py", Content: "def add(a, b):\n    return a + b\n", Role: problems.RoleSource},
	}

	_, err := GenerateTestSuite(context.Background(), &fakeModel{}, sourceOnly, nil)
	if err == nil {
		t.Fatal("expected an error for missing spec file, got nil")
	}
	if !strings.Contains(err.Error(), "requires a spec file") {
		t.Fatalf("expected missing-spec error, got %q", err.Error())
	}
}

func TestGenerateTestSuite_ErrorsOnMissingSourceFile(t *testing.T) {
	specOnly := []problems.ProblemFile{
		{Path: "README.md", Content: "# Spec\n", Role: problems.RoleSpec},
	}

	_, err := GenerateTestSuite(context.Background(), &fakeModel{}, specOnly, nil)
	if err == nil {
		t.Fatal("expected an error for missing source file, got nil")
	}
	if !strings.Contains(err.Error(), "requires at least one source file") {
		t.Fatalf("expected missing-source error, got %q", err.Error())
	}
}

func TestGenerateTestSuite_PropagatesGenerateStructuredErrorImmediately(t *testing.T) {
	model := &fakeModel{
		apiErr: &goai.APIError{Message: "invalid api key", StatusCode: 401, IsRetryable: false},
	}

	_, err := GenerateTestSuite(context.Background(), model, testSuiteInputFiles, nil)
	if err == nil {
		t.Fatal("expected an error for invalid API key, got nil")
	}
	if !strings.Contains(err.Error(), "invalid or missing API key") {
		t.Fatalf("expected the underlying GenerateStructured error to propagate, got %q", err.Error())
	}
	if len(model.prompts) != 1 {
		t.Fatalf("expected exactly 1 call — a provider error must not trigger shape retries, got %d", len(model.prompts))
	}
}

func TestValidateTestShape(t *testing.T) {
	existing := []problems.ProblemFile{
		{Path: "main.py", Content: "pass", Role: problems.RoleSource},
		{Path: "README.md", Content: "# Spec", Role: problems.RoleSpec},
	}

	validMethodTests := map[string][]string{"add": {"test_main.py::test_add"}}

	tests := []struct {
		name    string
		result  testSuiteOutput
		wantErr bool
	}{
		{
			name: "valid shape",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "def test_add():\n    pass\n", Role: problems.RoleTest},
				},
				MethodTests: validMethodTests,
			},
			wantErr: false,
		},
		{
			name:    "no files",
			result:  testSuiteOutput{Files: nil, MethodTests: validMethodTests},
			wantErr: true,
		},
		{
			name: "no test file",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "helpers.py", Content: "pass", Role: problems.RoleSource},
				},
				MethodTests: validMethodTests,
			},
			wantErr: true,
		},
		{
			name: "non-test role smuggled alongside a valid test file",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "pass", Role: problems.RoleTest},
					{Path: "helpers.py", Content: "pass", Role: problems.RoleSource},
				},
				MethodTests: validMethodTests,
			},
			wantErr: true,
		},
		{
			name: "collides with existing file",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "main.py", Content: "pass", Role: problems.RoleTest},
				},
				MethodTests: validMethodTests,
			},
			wantErr: true,
		},
		{
			name: "duplicate paths among new files",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "pass", Role: problems.RoleTest},
					{Path: "test_main.py", Content: "pass", Role: problems.RoleTest},
				},
				MethodTests: validMethodTests,
			},
			wantErr: true,
		},
		{
			name: "empty method_tests",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "pass", Role: problems.RoleTest},
				},
				MethodTests: nil,
			},
			wantErr: true,
		},
		{
			name: "method_tests entry with no tests",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "pass", Role: problems.RoleTest},
				},
				MethodTests: map[string][]string{"add": {}},
			},
			wantErr: true,
		},
		{
			name: "malformed test identifier missing ::",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "pass", Role: problems.RoleTest},
				},
				MethodTests: map[string][]string{"add": {"test_main.py.test_add"}},
			},
			wantErr: true,
		},
		{
			name: "test identifier references a file that was not returned",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "pass", Role: problems.RoleTest},
				},
				MethodTests: map[string][]string{"add": {"test_other.py::test_add"}},
			},
			wantErr: true,
		},
		{
			name: "generated test omitted from method_tests",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "def test_add():\n    pass\n\ndef test_default():\n    pass\n", Role: problems.RoleTest},
				},
				MethodTests: map[string][]string{"add": {"test_main.py::test_add"}},
			},
			wantErr: true,
		},
		{
			name: "method_tests references a nonexistent generated test",
			result: testSuiteOutput{
				Files: []problems.ProblemFile{
					{Path: "test_main.py", Content: "def test_add():\n    pass\n", Role: problems.RoleTest},
				},
				MethodTests: map[string][]string{"add": {"test_main.py::test_missing"}},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTestShape(tt.result, existing)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateTestShape() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
