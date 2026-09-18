package generation

import "math/rand/v2"

// Domain is a real-world industry a generated problem's codebase is themed
// around (e.g. a fintech ledger vs. an e-commerce checkout flow).
type Domain string

const (
	DomainFintech      Domain = "fintech"
	DomainHealthcare   Domain = "healthcare"
	DomainEcommerce    Domain = "ecommerce"
	DomainLogistics    Domain = "logistics"
	DomainSocialMedia  Domain = "social-media"
	DomainEdtech       Domain = "edtech"
	DomainTravel       Domain = "travel"
	DomainHRRecruiting Domain = "hr-recruiting"
	DomainRealEstate   Domain = "real-estate"
	DomainDevToolsSaaS Domain = "devtools-saas"
)

var domains = []Domain{
	DomainFintech,
	DomainHealthcare,
	DomainEcommerce,
	DomainLogistics,
	DomainSocialMedia,
	DomainEdtech,
	DomainTravel,
	DomainHRRecruiting,
	DomainRealEstate,
	DomainDevToolsSaaS,
}

func Domains() []Domain {
	return append([]Domain(nil), domains...)
}

// TaskTypes is a combination of task types a generated problem exercises.
// Values mirror the problems.task_types CHECK constraint in
// migrations/000001_create_problems_table.up.sql — keep both in sync by hand.
type TaskTypes string

const (
	TaskBugFix                               TaskTypes = "bug-fix"
	TaskStubCompletion                       TaskTypes = "stub-completion"
	TaskFeatureExtension                     TaskTypes = "feature-extension"
	TaskBugFixStubCompletion                 TaskTypes = "bug-fix+stub-completion"
	TaskBugFixFeatureExtension               TaskTypes = "bug-fix+feature-extension"
	TaskStubCompletionFeatureExtension       TaskTypes = "stub-completion+feature-extension"
	TaskBugFixStubCompletionFeatureExtension TaskTypes = "bug-fix+stub-completion+feature-extension"
)

var taskTypeCombinations = []TaskTypes{
	TaskBugFix,
	TaskStubCompletion,
	TaskFeatureExtension,
	TaskBugFixStubCompletion,
	TaskBugFixFeatureExtension,
	TaskStubCompletionFeatureExtension,
	TaskBugFixStubCompletionFeatureExtension,
}

// Difficulty mirrors the problems.difficulty CHECK constraint in
// migrations/000001_create_problems_table.up.sql — keep both in sync by hand.
// It is sampled once, up front, and reused as both the pre-generation size
// hint and the problem's stored difficulty label — the two are not tracked
// separately.
type Difficulty string

const (
	DifficultyEasy   Difficulty = "easy"
	DifficultyMedium Difficulty = "medium"
	DifficultyHard   Difficulty = "hard"
)

var difficulties = []Difficulty{
	DifficultyEasy,
	DifficultyMedium,
	DifficultyHard,
}

func Difficulties() []Difficulty {
	return append([]Difficulty(nil), difficulties...)
}

// SeedParams is one sampled generation seed: a domain, task-type
// combination, and difficulty to hand to the reference-implementation agent.
type SeedParams struct {
	Domain     Domain
	TaskTypes  TaskTypes
	Difficulty Difficulty
}

// Sample draws a seed for one generation attempt. Each of the three fields
// is chosen independently and uniformly at random, with no awareness of
// existing corpus state — repeat or lopsided draws are expected and are
// handled downstream by dedup-retrieval, not here. Weighted sampling that
// balances against corpus state is deferred until there's real usage data
// to weight against.
func Sample() SeedParams {
	return SeedParams{
		Domain:     domains[rand.IntN(len(domains))],
		TaskTypes:  taskTypeCombinations[rand.IntN(len(taskTypeCombinations))],
		Difficulty: difficulties[rand.IntN(len(difficulties))],
	}
}
