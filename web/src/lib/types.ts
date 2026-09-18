export type UUID = string & { readonly _brand: 'UUID' }

export type ProblemFileRole = 'source' | 'starter' | 'test' | 'spec'

export interface ProblemFile {
  path: string
  content: string
  role: ProblemFileRole
}

// Mirrors server/internal/submissions/submissions.go TestCaseResult.
// message is only present when the test failed and a traceback was captured.
export interface TestCaseResult {
  test_id: string
  path: string
  name: string
  passed: boolean
  message?: string
}

// Mirrors the POST /submissions response shape from
// server/cmd/api/handlers/create_submission_handler.go.
export interface SubmissionResult {
  id: UUID
  problem_id: UUID
  status: string
  status_description: string
  passed: boolean
  cases: TestCaseResult[]
  created_at: string
}

// Mirrors GET /problems/{id}/submissions history items.
export interface HistoryItem {
  id: UUID
  passed: boolean
  language: string
  created_at: string
}

// Mirrors server/cmd/api/handlers/get_problem_handler.go GetProblemResponse.
export interface ProblemDetail {
  id: UUID
  domain: string
  task_types: string
  difficulty: string
  title: string
  language: string
  files: ProblemFile[]
  created_at: string
}

export interface CandidateFile {
  path: string
  content: string
}

export interface SubmitCodeRequest {
  problem_id: UUID
  files: CandidateFile[]
}

// Mirrors server/cmd/api/handlers/submission_history_handler.go
// listSubmissionHistoryResponse. limit is what the page count is derived from —
// the server owns the page size (it clamps limit to 1..100), so the client
// must read it back rather than assume its own requested value was honoured.
export interface ListSubmissionsResponse {
  data: HistoryItem[]
  total: number
  limit: number
  offset: number
}
