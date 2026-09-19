import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { unwrap, useApiClient } from '@/lib/api'
import type { Difficulty, Domain } from '@/lib/problems'
import type { UUID, SubmitCodeRequest, RunTestsRequest } from '@/lib/types'

export type {
  Problem,
  ProblemDetail,
  SubmitCodeRequest,
  RunTestsRequest,
  ListProblemsResponse,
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

export function useProblems(params: ProblemListParams) {
  const client = useApiClient()

  return useQuery({
    queryKey: [
      'problems',
      params.difficulty ?? null,
      params.domain ?? null,
      params.page,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/problems', {
          params: {
            query: {
              difficulty: params.difficulty,
              domain: params.domain,
              limit: PROBLEMS_PAGE_SIZE,
              offset: (params.page - 1) * PROBLEMS_PAGE_SIZE,
            },
          },
          signal,
        }),
      ),
    placeholderData: keepPreviousData,
  })
}

export function useProblem(id: UUID) {
  const client = useApiClient()

  return useQuery({
    queryKey: ['problem', id],
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/problems/{id}', {
          params: { path: { id } },
          signal,
        }),
      ),
  })
}

/**
 * The ephemeral "Run Tests" path: grade the candidate's files and return the
 * results without persisting anything. Nothing is written, so — unlike
 * useSubmitCode — there is no history to invalidate and no completion state to
 * refresh.
 */
export function useRunTests() {
  const client = useApiClient()

  return useMutation({
    mutationFn: async (req: RunTestsRequest) =>
      unwrap(await client.POST('/runs', { body: req })),
  })
}

export function useSubmitCode() {
  const client = useApiClient()
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: async (req: SubmitCodeRequest) =>
      unwrap(await client.POST('/submissions', { body: req })),
    // A successful submit is a new row in this problem's history, so the cache
    // for it is stale the moment the mutation resolves. Invalidating here
    // rather than at the call site means every caller gets it — a submit
    // added elsewhere later can't silently leave the list showing yesterday's
    // attempts. The key is a prefix, so all cached pages are invalidated.
    //
    // A passing submit can also flip a problem from unsolved to solved, so the
    // problems list (which now carries a per-user `solved` flag) is stale too;
    // its key is likewise a prefix covering every filter/page combination.
    onSuccess: (_result, variables) => {
      queryClient.invalidateQueries({
        queryKey: submissionsKey(variables.problem_id),
      })
      queryClient.invalidateQueries({ queryKey: ['problems'] })
    },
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
  const client = useApiClient()

  return useQuery({
    queryKey: submissionsKey(problemId, page),
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/problems/{id}/submissions', {
          params: {
            path: { id: problemId },
            query: {
              limit: SUBMISSIONS_PAGE_SIZE,
              offset: (page - 1) * SUBMISSIONS_PAGE_SIZE,
            },
          },
          signal,
        }),
      ),
    enabled,
    // Paging keeps the previous page on screen instead of flashing the
    // loading state, matching useProblems.
    placeholderData: keepPreviousData,
  })
}
