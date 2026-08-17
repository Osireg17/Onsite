CREATE TABLE problem_language_variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    problem_id UUID NOT NULL REFERENCES problems(id) ON DELETE CASCADE,
    language TEXT NOT NULL CHECK (language = 'python'),
    file_manifest JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (problem_id, language)
);

CREATE INDEX idx_problem_language_variants_problem_id ON problem_language_variants(problem_id);
