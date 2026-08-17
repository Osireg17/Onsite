package generator

import (
	"os"
	"path/filepath"

	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

// dumpFiles writes a rejected generation's files to a temp directory so the
// actual generated content can be inspected directly rather than
// reconstructed from logs or traces. Debug aid only — nothing reaches the
// corpus on rejection, so this is not a durable artifact.
func dumpFiles(files []problems.ProblemFile) error {
	dir, err := os.MkdirTemp("", "onsite-generator-rejected-*")
	if err != nil {
		return err
	}

	for _, f := range files {
		// Source and starter files share the same Path (same file, two
		// versions) — namespace by role so both survive on disk instead of
		// one silently overwriting the other.
		path := filepath.Join(dir, string(f.Role), filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(f.Content), 0o644); err != nil {
			return err
		}
	}

	zap.L().Info("dumped rejected generation's files for inspection", zap.String("dir", dir))
	return nil
}
