// Package problems holds the domain types shared across the generation
// pipeline's agent stages (reference implementation, transform, test-suite)
// for representing a problem's files.
package problems

// FileRole identifies what part a file plays in a generated problem.
// source and spec are produced by the reference implementation agent;
// starter and test are produced by later pipeline stages (transform and
// test-suite agents, not yet built) and are defined here now so all stages
// share one type.
type FileRole string

const (
	// RoleSource is a reference-implementation code file.
	RoleSource FileRole = "source"
	// RoleSpec is the markdown spec documenting the API surface.
	RoleSpec FileRole = "spec"
	// RoleStarter is candidate-facing starter code (stub/defect-injected).
	RoleStarter FileRole = "starter"
	// RoleTest is a read-only test file written against the spec.
	RoleTest FileRole = "test"
)

// ProblemFile is one file belonging to a generated problem.
type ProblemFile struct {
	Path    string   `json:"path"`
	Content string   `json:"content"`
	Role    FileRole `json:"role"`
}
