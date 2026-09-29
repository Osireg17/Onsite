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

// The server caps `limit` at 100.
export const ADMIN_PAGE_SIZE_OPTIONS = [10, 25, 50, 100] as const
export const DEFAULT_ADMIN_PAGE_SIZE: number = ADMIN_PAGE_SIZE_OPTIONS[0]
const RUNS_POLL_MS = 3000

export function isRunActive(run: Pick<AdminRun, 'status'>) {
  return run.status === 'queued' || run.status === 'running'
}

export function useAdminProblems(
  page: number,
  pageSize: number = DEFAULT_ADMIN_PAGE_SIZE,
) {
  const client = useAdminClient()

  return useQuery({
    queryKey: ['admin', 'problems', page, pageSize],
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/problems', {
          params: {
            query: {
              limit: pageSize,
              offset: (page - 1) * pageSize,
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
export function useAdminRuns(
  page: number,
  pageSize: number = DEFAULT_ADMIN_PAGE_SIZE,
) {
  const client = useAdminClient()

  return useQuery({
    queryKey: ['admin', 'runs', page, pageSize],
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/runs', {
          params: {
            query: {
              limit: pageSize,
              offset: (page - 1) * pageSize,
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

/**
 * Whether a generation run is in flight, independent of which runs page is on
 * screen. Only one run can be active at a time and the list is newest-first, so
 * the latest run alone decides it. Polls while active, so completion is seen
 * even when the admin has paged away from the active run.
 */
export function useAdminRunActive(): boolean {
  const client = useAdminClient()

  const { data } = useQuery({
    queryKey: ['admin', 'runs', 'latest'],
    queryFn: async ({ signal }) =>
      unwrap(
        await client.GET('/runs', {
          params: { query: { limit: 1, offset: 0 } },
          signal,
        }),
      ),
    refetchInterval: (query) =>
      query.state.data?.data.some(isRunActive) ? RUNS_POLL_MS : false,
    retry: (count, error) => !isForbidden(error) && count < 3,
  })

  return data?.data.some(isRunActive) ?? false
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
