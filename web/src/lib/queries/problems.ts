import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useApiClient } from '@/lib/api'
import type { Difficulty, Domain } from '@/lib/problems'
import type {
  UUID,
  SubmissionResult,
  ProblemDetail,
  SubmitCodeRequest,
  ListSubmissionsResponse,
} from '@/lib/types'

export type {
  ProblemDetail,
  SubmitCodeRequest,
  ListSubmissionsResponse,
} from '@/lib/types'

export const PROBLEMS_PAGE_SIZE = 20
export const SUBMISSIONS_PAGE_SIZE = 20

/**
 * Cache key for one problem's attempt history.
 *
 * The page is part of the key so pages don't overwrite each other, and it is
 * appended last so that ['submissions', problemId] still prefix-matches every
 * page — which is what lets a new submission invalidate all of them at once.
 */
function submissionsKey(problemId: UUID, page?: number) {
  return page === undefined
    ? (['submissions', problemId] as const)
    : (['submissions', problemId, page] as const)
}

export interface ProblemListParams {
  difficulty?: Difficulty
  domain?: Domain
  page: number
}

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

// Mirrors the limit/offset query parameters parsed in
// server/cmd/api/handlers/submission_history_handler.go.
export function buildSubmissionsPath(problemId: UUID, page: number): string {
  const search = new URLSearchParams()
  search.set('limit', String(SUBMISSIONS_PAGE_SIZE))
  search.set('offset', String((page - 1) * SUBMISSIONS_PAGE_SIZE))

  return `/problems/${problemId}/submissions?${search.toString()}`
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
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (req: SubmitCodeRequest) =>
      apiFetch<SubmissionResult>('/submissions', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(req),
      }),
    // A successful run is a new row in this problem's history, so the cache
    // for it is stale the moment the mutation resolves. Invalidating here
    // rather than at the call site means every caller gets it — a submit
    // added elsewhere later can't silently leave the list showing yesterday's
    // attempts. The key is a prefix, so all cached pages are invalidated.
    onSuccess: (_result, variables) =>
      queryClient.invalidateQueries({
        queryKey: submissionsKey(variables.problem_id),
      }),
  })
}

/**
 * One page of the current user's attempts at a problem.
 *
 * `enabled` is how the workspace keeps this off the critical path — the
 * history tab is one of three, so nothing is fetched until a candidate
 * actually opens it.
 */
export function useSubmissionHistory(
  problemId: UUID,
  page: number,
  enabled: boolean,
) {
  const apiFetch = useApiClient()

  return useQuery({
    queryKey: submissionsKey(problemId, page),
    queryFn: ({ signal }) =>
      apiFetch<ListSubmissionsResponse>(buildSubmissionsPath(problemId, page), {
        signal,
      }),
    enabled,
    // Paging keeps the previous page on screen instead of flashing the
    // loading state, matching useProblems.
    placeholderData: keepPreviousData,
  })
}
