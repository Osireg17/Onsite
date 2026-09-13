CREATE INDEX idx_submissions_user_problem_created_at
    ON submissions (user_id, problem_id, created_at DESC, id DESC);
