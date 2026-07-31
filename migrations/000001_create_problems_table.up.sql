CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE problems (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    domain TEXT NOT NULL,
    task_types TEXT NOT NULL CHECK (task_types IN (
        'bug-fix',
        'stub-completion',
        'feature-extension',
        'bug-fix+stub-completion',
        'bug-fix+feature-extension',
        'stub-completion+feature-extension',
        'bug-fix+stub-completion+feature-extension'
    )),
    difficulty TEXT NOT NULL CHECK (difficulty IN ('easy', 'medium', 'hard')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE problem_quality_scores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    problem_id UUID NOT NULL REFERENCES problems(id) ON DELETE CASCADE,
    dimension TEXT NOT NULL,
    score NUMERIC NOT NULL,
    computed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
