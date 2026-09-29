import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { ApiError, unwrap, useAdminClient } from '@/lib/api'
import type { components } from '@/lib/admin-schema.gen'

type Schemas = components['schemas']

export type AdminRun = Schemas['AdminRun']
export type AdminProblem = Schemas['AdminProblem']
export type ListAdminRunsResponse = Schemas['ListRunsResponse']
export type ListAdminProblemsResponse = Schemas['ListProblemsResponse']

export const ADMIN_PAGE_SIZE = 20
const RUNS_POLL_MS = 3000

export function isRunActive(run: Pick<AdminRun, 'status'>) {
  return run.status === 'queued' || run.status === 'running'
}

export function useAdminProblems(page: number) {
  const client = useAdminClient()

  return useQuery({
    queryKey: ['admin', 'problems', page],
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/problems', {
          params: {
            query: {
              limit: ADMIN_PAGE_SIZE,
              offset: (page - 1) * ADMIN_PAGE_SIZE,
            },
          },
          signal,
        }),
      ),
    placeholderData: keepPreviousData,
    // A 403 will not change on retry, and retrying delays the redirect.
    retry: (count, error) => !isForbidden(error) && count < 3,
  })
}

/**
 * One page of runs. Polls only while the page on screen holds a queued or
 * running run, so an idle admin page makes no background requests and polling
 * stops by itself once every run is terminal.
 */
export function useAdminRuns(page: number) {
  const client = useAdminClient()

  return useQuery({
    queryKey: ['admin', 'runs', page],
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/runs', {
          params: {
            query: {
              limit: ADMIN_PAGE_SIZE,
              offset: (page - 1) * ADMIN_PAGE_SIZE,
            },
          },
          signal,
        }),
      ),
    placeholderData: keepPreviousData,
    refetchInterval: (query) =>
      query.state.data?.data.some(isRunActive) ? RUNS_POLL_MS : false,
    retry: (count, error) => !isForbidden(error) && count < 3,
  })
}

export type StartGenerationResult =
  { outcome: 'started' } | { outcome: 'already-active' }

/**
 * Asks the generator to start a run. The generator allows one active run, so
 * a 409 is an expected outcome rather than a failure: it resolves as
 * 'already-active' and the runs list is refreshed to show the active run.
 */
export function useStartGeneration() {
  const client = useAdminClient()
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: async (): Promise<StartGenerationResult> => {
      try {
        unwrap(await client.POST('/generate'))
        return { outcome: 'started' }
      } catch (error) {
        if (error instanceof ApiError && error.status === 409) {
          return { outcome: 'already-active' }
        }
        throw error
      }
    },
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ['admin', 'runs'] }),
  })
}

export function isForbidden(error: unknown) {
  return error instanceof ApiError && error.status === 403
}
