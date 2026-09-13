// Package grading packages a codebase (implementation + tests) as a Judge0
// submission and parses its graded outcome. It is shared by internal/qa (the
// generator's QA harness, grading reference/starter code against generated
// tests) and internal/submissions (grading a candidate's submitted code
// against the same canonical tests) — both need the exact same zip-of-files,
// dependency-free test-runner script, and PASS/FAIL parsing, and drift
// between two copies of that mechanism would break the guarantee that a
// test suite runs identically regardless of whose code it's checking.
package grading

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
)

// pythonLanguageID is Judge0's id for Python 3.12.5, fetched live from
// GET /languages — Judge0's version-to-id mapping isn't documented as
// stable, so this is confirmed against the actual instance rather than
// assumed.
const pythonLanguageID = 100

// testRunnerScript is the Judge0 submission's entry point (source_code). It
// does not use pytest: Judge0's sandbox has no network access to install
// anything, and pytest is not preinstalled, so this is a small,
// dependency-free runner using only the standard library. It discovers every
// test_*.py file, imports it, calls every top-level test_* function, and
// prints one "PASS path::name" or "FAIL path::name" line per test — the only
// channel Judge0 hands back to us. A module that fails to import (e.g. a
// syntax error) has none of its tests printed at all, which callers treat as
// "crashed before these tests could run" rather than "failed". Every
// traceback it prints to stderr is preceded by a "---TRACEBACK path::name"
// delimiter line, so a single run's combined stderr can be split back into
// one exact traceback per test id.
const testRunnerScript = `import importlib.util
import os
import sys
import traceback


def discover_test_files():
    files = []
    for root, _, names in os.walk("."):
        for name in names:
            if name.startswith("test_") and name.endswith(".py"):
                path = os.path.relpath(os.path.join(root, name), ".")
                files.append(path.replace(os.sep, "/"))
    return sorted(files)


def load_module(path):
    module_name = path.replace("/", "_")[:-3]
    spec = importlib.util.spec_from_file_location(module_name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[module_name] = module
    spec.loader.exec_module(module)
    return module


def main():
    sys.path.insert(0, ".")
    for path in discover_test_files():
        try:
            module = load_module(path)
        except Exception:
            print("---TRACEBACK " + path, file=sys.stderr)
            traceback.print_exc()
            continue
        for name in sorted(vars(module)):
            if not name.startswith("test_"):
                continue
            func = vars(module)[name]
            if not callable(func):
                continue
            try:
                func()
                print("PASS " + path + "::" + name)
            except Exception:
                print("FAIL " + path + "::" + name)
                print("---TRACEBACK " + path + "::" + name, file=sys.stderr)
                traceback.print_exc()


if __name__ == "__main__":
    main()
`

// Outcomes maps a test id ("path::test_name") to whether it passed. A test
// id that never appears in the map at all (as opposed to appearing and
// having failed) signals the run crashed before that test could execute.
type Outcomes map[string]bool

// Run packages implementation and tests as a Judge0 submission, submits
// testRunnerScript as the entry point, and parses the resulting
// "PASS"/"FAIL" lines into Outcomes. It does not interpret what a
// non-Accepted terminal status means — that's a judgment call specific to
// each caller's domain (a QA-harness defect vs. a candidate's code crashing)
// — it only returns the raw Judge0 result alongside whatever outcomes could
// be parsed (empty if the run never printed valid PASS/FAIL output).
//
// Signals:
//   - Building the submission zip fails (an invalid path in implementation
//     or tests) → wrapped error.
//   - The Judge0 client call itself fails (network, timeout, non-2xx
//     response) → wrapped error. This is the only error path — a run that
//     completes but lands on a non-Accepted status is not an error.
func Run(ctx context.Context, client *judge0.Client, implementation, tests []problems.ProblemFile, limits judge0.Limits) (judge0.Result, Outcomes, error) {
	zipBytes, err := buildAdditionalFilesZip(implementation, tests)
	if err != nil {
		return judge0.Result{}, nil, fmt.Errorf("grading: building submission zip: %w", err)
	}

	result, err := client.Run(ctx, judge0.RunRequest{
		LanguageID:         pythonLanguageID,
		SourceCode:         testRunnerScript,
		AdditionalFilesZip: zipBytes,
	}, limits)
	if err != nil {
		return judge0.Result{}, nil, fmt.Errorf("grading: judge0 submission: %w", err)
	}

	return result, parseTestOutcomes(result.Stdout), nil
}

// buildAdditionalFilesZip packages implementation and tests into a zip for
// Judge0's additional_files — no run/compile scripts needed, since
// testRunnerScript (submitted separately as source_code) is Judge0's normal
// Python entry point.
func buildAdditionalFilesZip(implementation, tests []problems.ProblemFile) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)

	for _, f := range implementation {
		if err := writeZipEntry(w, f.Path, []byte(f.Content)); err != nil {
			return nil, err
		}
	}
	for _, f := range tests {
		if err := writeZipEntry(w, f.Path, []byte(f.Content)); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeZipEntry(w *zip.Writer, name string, content []byte) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(os.FileMode(0o644))

	entryWriter, err := w.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = entryWriter.Write(content)
	return err
}

// ParseTracebacks splits stderr from testRunnerScript into a map of
// testID → traceback text. The runner emits "---TRACEBACK id" on its own
// line immediately before printing each traceback, where id is either
// "path::test_name" for a failing test function or just "path" for a module
// that failed to import. Everything from a delimiter to the next (or end of
// input) is the traceback body for that id. Empty or all-passing stderr
// returns an empty map.
func ParseTracebacks(stderr string) map[string]string {
	out := make(map[string]string)
	var currentID string
	var buf strings.Builder
	for line := range strings.SplitSeq(stderr, "\n") {
		if id, ok := strings.CutPrefix(line, "---TRACEBACK "); ok {
			if currentID != "" {
				out[currentID] = strings.TrimSpace(buf.String())
			}
			currentID = strings.TrimSpace(id)
			buf.Reset()
		} else if currentID != "" {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	if currentID != "" {
		out[currentID] = strings.TrimSpace(buf.String())
	}
	return out
}

// parseTestOutcomes parses testRunnerScript's "PASS path::name" /
// "FAIL path::name" output lines into Outcomes. Unrecognized lines (stray
// output, if any) are ignored rather than treated as errors.
func parseTestOutcomes(stdout string) Outcomes {
	outcomes := make(Outcomes)
	for line := range strings.SplitSeq(stdout, "\n") {
		line = strings.TrimSpace(line)
		if id, ok := strings.CutPrefix(line, "PASS "); ok {
			outcomes[id] = true
		} else if id, ok := strings.CutPrefix(line, "FAIL "); ok {
			outcomes[id] = false
		}
	}
	return outcomes
}
