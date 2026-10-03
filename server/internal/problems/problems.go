// Package problems holds the domain types shared across the generation
// pipeline's agent stages (reference implementation, transform, test-suite)
// for representing a problem's files.
package problems

import (
	"path"
	"strings"
)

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
	// RoleProblem is the candidate-facing problem statement: what the
	// codebase does and what the candidate must fix, finish, or add. Distinct
	// from RoleSpec, which documents the API without saying what to do.
	RoleProblem FileRole = "problem"
)

// ProblemFile is one file belonging to a generated problem.
type ProblemFile struct {
	Path    string   `json:"path"`
	Content string   `json:"content"`
	Role    FileRole `json:"role" enum:"source,spec,starter,test,problem"`
}

// ValidPath reports whether p is safe to use as a relative file path — under
// a local temp directory or as a zip entry name. Every ProblemFile.Path
// originates from an LLM call and must be validated before it touches the
// filesystem or an archive: an absolute path or a "../" segment could escape
// whatever directory it's joined into (zip slip), and an empty or "."/".."
// path resolves to nothing usable.
func ValidPath(p string) bool {
	if p == "" || path.IsAbs(p) {
		return false
	}
	cleaned := path.Clean(p)
	return cleaned != "." && cleaned != ".." && !strings.HasPrefix(cleaned, "../")
}
