CREATE TABLE generation_runs (
    id UUID PRIMARY KEY,
    river_job_id BIGINT NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('queued', 'running', 'succeeded', 'rejected', 'failed')),
    domain TEXT,
    task_types TEXT,
    difficulty TEXT,
    qa_reasons JSONB NOT NULL DEFAULT '[]'::jsonb,
    qa_categories JSONB NOT NULL DEFAULT '[]'::jsonb,
    failure TEXT,
    problem_id UUID REFERENCES problems(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

-- Generation is deliberately serialized because each run is expensive. This
-- application-level invariant also makes the active run discoverable without
-- relying on River's internal retention policy.
CREATE UNIQUE INDEX generation_runs_one_active_idx
    ON generation_runs ((1))
    WHERE status IN ('queued', 'running');
