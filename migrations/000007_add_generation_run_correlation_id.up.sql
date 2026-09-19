ALTER TABLE generation_runs ADD COLUMN correlation_id UUID;

-- Existing run records predate correlation IDs. Reusing their immutable run ID
-- makes them traceable without requiring a database UUID extension.
UPDATE generation_runs SET correlation_id = id WHERE correlation_id IS NULL;

ALTER TABLE generation_runs ALTER COLUMN correlation_id SET NOT NULL;
