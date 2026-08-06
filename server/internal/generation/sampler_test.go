package generation

import "testing"

const sampleTrials = 1000

func TestSample_AlwaysReturnsKnownValues(t *testing.T) {
	validDomains := toSet(domains)
	validTaskTypes := toSet(taskTypeCombinations)
	validDifficulties := toSet(difficulties)

	for range sampleTrials {
		got := Sample()

		if !validDomains[got.Domain] {
			t.Fatalf("Sample() returned unknown domain %q", got.Domain)
		}
		if !validTaskTypes[got.TaskTypes] {
			t.Fatalf("Sample() returned unknown task types %q", got.TaskTypes)
		}
		if !validDifficulties[got.Difficulty] {
			t.Fatalf("Sample() returned unknown difficulty %q", got.Difficulty)
		}
	}
}

func TestSample_CoversAllDomainsOverManyTrials(t *testing.T) {
	seen := make(map[Domain]bool)
	for range sampleTrials {
		seen[Sample().Domain] = true
	}

	for _, d := range domains {
		if !seen[d] {
			t.Errorf("domain %q never sampled in %d trials", d, sampleTrials)
		}
	}
}

func TestSample_CoversAllTaskTypesOverManyTrials(t *testing.T) {
	seen := make(map[TaskTypes]bool)
	for range sampleTrials {
		seen[Sample().TaskTypes] = true
	}

	for _, tt := range taskTypeCombinations {
		if !seen[tt] {
			t.Errorf("task types %q never sampled in %d trials", tt, sampleTrials)
		}
	}
}

func TestSample_CoversAllDifficultiesOverManyTrials(t *testing.T) {
	seen := make(map[Difficulty]bool)
	for range sampleTrials {
		seen[Sample().Difficulty] = true
	}

	for _, diff := range difficulties {
		if !seen[diff] {
			t.Errorf("difficulty %q never sampled in %d trials", diff, sampleTrials)
		}
	}
}

func toSet[T comparable](items []T) map[T]bool {
	set := make(map[T]bool, len(items))
	for _, item := range items {
		set[item] = true
	}
	return set
}
