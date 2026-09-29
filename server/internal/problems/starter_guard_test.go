package problems

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/generation"
)

func TestSaveAcceptedRejectsMissingStarterBeforeStorage(t *testing.T) {
	id, err := SaveAccepted(context.Background(), nil, nil, generation.SeedParams{}, "bad problem", []ProblemFile{
		{Path: "README.md", Role: RoleSpec, Content: "spec"},
		{Path: "test_main.py", Role: RoleTest, Content: "pass"},
	})

	if id != uuid.Nil {
		t.Fatalf("id = %s, want nil UUID", id)
	}
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

func TestValidateManifestRequiresStarter(t *testing.T) {
	if err := validateManifest([]ManifestEntry{{Path: "README.md", Role: RoleSpec}}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
	if err := validateManifest([]ManifestEntry{{Path: "main.py", Role: RoleStarter}}); err != nil {
		t.Fatalf("valid manifest error = %v", err)
	}
}
