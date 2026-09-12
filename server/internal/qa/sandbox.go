package qa

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/osiobomighie/onsite/server/internal/judge0"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

// Judge0 execution limits, per the doc's mitigation guidance to never rely
// on Judge0's own defaults.
const (
	submissionCPUTimeSeconds = 10
	submissionMemoryKB       = 256000
)

// judge0StatusAccepted is Judge0's status id for "the submission ran to
// completion with exit code 0" — any other terminal status (a runtime
// error, time limit exceeded, etc.) means the run script itself failed,
// which is worth logging in full to diagnose, since it's distinct from
// "tests failed" (which still exits the script cleanly).
const judge0StatusAccepted = 3

// pythonLanguageID is Judge0's id for Python 3.12.5, fetched live from
// GET /languages — Judge0's version-to-id mapping isn't documented as
// stable, so this is confirmed against the actual instance rather than
// assumed.
const pythonLanguageID = 100

// testRunnerScript is the Judge0 submission's entry point (source_code).
// It does not use pytest: Judge0's sandbox has no network access to
// install anything, and pytest is not preinstalled, so this is a small,
// dependency-free runner using only the standard library. It discovers
// every test_*.py file, imports it, calls every top-level test_* function,
// and prints one "PASS path::name" or "FAIL path::name" line per test —
// the only channel Judge0 hands back to us. A module that fails to import
// (e.g. a syntax error) has none of its tests printed at all, which is
// this package's deliberate signal for "crashed before these tests could
// run" rather than "failed" — see checkReference/checkStarter in
// harness.go. Every traceback it prints to stderr is preceded by a
// "---TRACEBACK path::name" delimiter line, so a single run's combined
// stderr can be split back into one exact traceback per test id — see
// stderrForTestID in harness.go.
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

// runSuite packages implementation (either the reference source files or
// the starter files) with tests as Judge0 additional files, submits
// testRunnerScript as the entry point, and parses the resulting
// "PASS"/"FAIL" lines into a map of "path::test_name" test ids to whether
// each one passed. The returned stderr is the run's raw combined output,
// carrying one delimited traceback per failing/crashed test — see
// stderrForTestID in harness.go for how a caller pulls one test's traceback
// back out of it.
func runSuite(ctx context.Context, client *judge0.Client, implementation, tests []problems.ProblemFile) (outcomes map[string]bool, stderr string, err error) {
	zipBytes, err := buildAdditionalFilesZip(implementation, tests)
	if err != nil {
		return nil, "", fmt.Errorf("building submission zip: %w", err)
	}

	result, err := client.Run(ctx, judge0.RunRequest{
		LanguageID:         pythonLanguageID,
		SourceCode:         testRunnerScript,
		AdditionalFilesZip: zipBytes,
	}, judge0.Limits{
		CPUTimeSeconds: submissionCPUTimeSeconds,
		MemoryKB:       submissionMemoryKB,
	})
	if err != nil {
		return nil, "", fmt.Errorf("judge0 submission: %w", err)
	}
	if result.StatusID != judge0StatusAccepted {
		zap.L().Warn("qa: submission did not reach Accepted status",
			zap.Int("status_id", result.StatusID),
			zap.String("status_description", result.StatusDescription),
			zap.String("stdout", result.Stdout),
			zap.String("stderr", result.Stderr),
			zap.String("compile_output", result.CompileOutput),
		)
		// A non-Accepted status (time limit exceeded, runtime error, etc.)
		// means the run script itself never finished normally — testRunnerScript
		// prints nothing but PASS/FAIL lines and always exits 0 when it does
		// run, so stdout here is not a trustworthy source of test outcomes and
		// must not be parsed as if it were.
		return nil, "", fmt.Errorf("submission did not reach Accepted status: %d %s (stderr=%q compile_output=%q)",
			result.StatusID, result.StatusDescription, result.Stderr, result.CompileOutput)
	}

	outcomes = parseTestOutcomes(result.Stdout)
	if len(outcomes) == 0 {
		zap.L().Warn("qa: no test outcomes parsed from submission output",
			zap.Int("status_id", result.StatusID),
			zap.String("stdout", result.Stdout),
			zap.String("stderr", result.Stderr),
		)
	}

	return outcomes, result.Stderr, nil
}

// buildAdditionalFilesZip packages implementation and tests into a zip for
// Judge0's additional_files — no run/compile scripts needed, since
// testRunnerScript (submitted separately as source_code) is Judge0's
// normal Python entry point.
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
	header.SetMode(0o644)

	entryWriter, err := w.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = entryWriter.Write(content)
	return err
}

// parseTestOutcomes parses testRunnerScript's "PASS path::name" /
// "FAIL path::name" output lines into a map of test id to whether it
// passed. A test id from methodTests that never appears in the returned
// map at all (as opposed to appearing and having failed) is this
// package's signal that the run crashed before that test could execute —
// see checkReference/checkStarter in harness.go. Unrecognized lines
// (stray output, if any) are ignored rather than treated as errors.
func parseTestOutcomes(stdout string) map[string]bool {
	outcomes := make(map[string]bool)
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
