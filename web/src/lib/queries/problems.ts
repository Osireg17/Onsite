import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query'
import { useApiClient } from '@/lib/api'
import type { Difficulty, Domain } from '@/lib/problems'
import type {
  UUID,
  SubmissionResult,
  CandidateFile,
  ProblemDetail,
  SubmitCodeRequest,
  ListSubmissionsResponse,
} from '@/lib/types'

export type {
  CandidateFile,
  ProblemDetail,
  SubmitCodeRequest,
  ListSubmissionsResponse,
} from '@/lib/types'

export const PROBLEMS_PAGE_SIZE = 20

export interface ProblemListParams {
  difficulty?: Difficulty
  domain?: Domain
  page: number
}

// Mirrors server/internal/problems/repository.go's Problem struct and
// cmd/api/handlers.go's listProblemsResponse. title is "" for a problem
// generated before the title column existed and not yet backfilled (see
// migrations/000005_add_title_to_problems) — callers should fall back to
// domain in that case.
export interface Problem {
  id: UUID
  domain: string
  task_types: string
  difficulty: string
  title: string
  created_at: string
}

export interface ListProblemsResponse {
  data: Problem[]
  total: number
  limit: number
  offset: number
}

// Mirrors cmd/api/handlers.go's list query parameters and
// server/internal/problems/repository.go's offset pagination.
export function buildProblemsPath(params: ProblemListParams): string {
  const search = new URLSearchParams()

  if (params.difficulty) {
    search.set('difficulty', params.difficulty)
  }
  if (params.domain) {
    search.set('domain', params.domain)
  }

  search.set('limit', String(PROBLEMS_PAGE_SIZE))
  search.set('offset', String((params.page - 1) * PROBLEMS_PAGE_SIZE))

  return `/problems?${search.toString()}`
}

export function useProblems(params: ProblemListParams) {
  const apiFetch = useApiClient()

  return useQuery({
    queryKey: [
      'problems',
      params.difficulty ?? null,
      params.domain ?? null,
      params.page,
    ],
    queryFn: ({ signal }) =>
      apiFetch<ListProblemsResponse>(buildProblemsPath(params), { signal }),
    placeholderData: keepPreviousData,
  })
}

export function buildProblemPath(id: UUID): string {
  return `/problems/${id}`
}

export function buildSubmissionsPath(problemId: UUID): string {
  return `/problems/${problemId}/submissions`
}

export function useProblem(id: UUID) {
  const apiFetch = useApiClient()

  return useQuery({
    queryKey: ['problem', id],
    queryFn: ({ signal }) =>
      apiFetch<ProblemDetail>(buildProblemPath(id), { signal }),
  })
}

export function useSubmitCode() {
  const apiFetch = useApiClient()

  return useMutation({
    mutationFn: (req: SubmitCodeRequest) =>
      apiFetch<SubmissionResult>('/submissions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(req),
      }),
  })
}

export function useSubmissionHistory(problemId: UUID, enabled: boolean) {
  const apiFetch = useApiClient()

  return useQuery({
    queryKey: ['submissions', problemId],
    queryFn: ({ signal }) =>
      apiFetch<ListSubmissionsResponse>(buildSubmissionsPath(problemId), {
        signal,
      }),
    enabled,
  })
}
