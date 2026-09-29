import * as React from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  DEFAULT_ADMIN_PAGE_SIZE,
  isRunActive,
  useAdminProblems,
  useAdminRuns,
  useStartGeneration,
} from './admin'

const client = { GET: vi.fn(), POST: vi.fn() }
vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  useAdminClient: () => client,
}))

function setup() {
  const queryClient = new QueryClient()
  function Wrapper({ children }: { children: React.ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    )
  }
  return { queryClient, wrapper: Wrapper }
}

function problemDetail(status: number) {
  return {
    error: { title: 'x', status },
    response: new Response(null, { status }),
  }
}

// The interval option is a function of the cached page; evaluate it directly
// instead of waiting on real timers.
function pollInterval(queryClient: QueryClient) {
  const query = queryClient.getQueryCache().findAll({
    queryKey: ['admin', 'runs'],
  })[0]
  const options = query.observers[0].options
  return (options.refetchInterval as (q: typeof query) => number | false)(query)
}

beforeEach(() => {
  client.GET.mockReset()
  client.POST.mockReset()
})

describe('useAdminRuns / useAdminProblems', () => {
  it('convert pages to offsets with the fixed page size', async () => {
    client.GET.mockResolvedValue({
      data: { data: [], total: 0 },
      response: new Response(),
    })
    const { wrapper } = setup()

    const runs = renderHook(() => useAdminRuns(3), { wrapper })
    const problems = renderHook(() => useAdminProblems(2), { wrapper })

    await waitFor(() => expect(runs.result.current.isSuccess).toBe(true))
    await waitFor(() => expect(problems.result.current.isSuccess).toBe(true))
    expect(client.GET).toHaveBeenCalledWith(
      '/runs',
      expect.objectContaining({
        params: {
          query: {
            limit: DEFAULT_ADMIN_PAGE_SIZE,
            offset: DEFAULT_ADMIN_PAGE_SIZE * 2,
          },
        },
      }),
    )
    expect(client.GET).toHaveBeenCalledWith(
      '/problems',
      expect.objectContaining({
        params: {
          query: {
            limit: DEFAULT_ADMIN_PAGE_SIZE,
            offset: DEFAULT_ADMIN_PAGE_SIZE,
          },
        },
      }),
    )
  })

  it('defaults to 10 per page and honours a custom page size', async () => {
    client.GET.mockResolvedValue({
      data: { data: [], total: 0 },
      response: new Response(),
    })
    const { wrapper } = setup()

    expect(DEFAULT_ADMIN_PAGE_SIZE).toBe(10)
    const { result } = renderHook(() => useAdminRuns(2, 50), { wrapper })

    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(client.GET).toHaveBeenCalledWith(
      '/runs',
      expect.objectContaining({
        params: { query: { limit: 50, offset: 50 } },
      }),
    )
  })

  it('does not retry a 403', async () => {
    client.GET.mockResolvedValue(problemDetail(403))
    const { wrapper } = setup()

    const { result } = renderHook(() => useAdminRuns(1), { wrapper })

    await waitFor(() => expect(result.current.isError).toBe(true))
    expect(client.GET).toHaveBeenCalledTimes(1)
  })

  it('polls while a run is queued or running, and stops once all are terminal', async () => {
    const run = (status: string) => ({ id: status, status })
    client.GET.mockResolvedValue({
      data: { data: [run('succeeded'), run('running')], total: 2 },
      response: new Response(),
    })
    const { queryClient, wrapper } = setup()
    const { result } = renderHook(() => useAdminRuns(1), { wrapper })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(pollInterval(queryClient)).toBe(3000)

    client.GET.mockResolvedValue({
      data: { data: [run('succeeded'), run('failed')], total: 2 },
      response: new Response(),
    })
    await act(() => result.current.refetch())
    await waitFor(() => expect(pollInterval(queryClient)).toBe(false))
  })
})

describe('isRunActive', () => {
  it.each([
    ['queued', true],
    ['running', true],
    ['succeeded', false],
    ['rejected', false],
    ['failed', false],
  ] as const)('%s -> %s', (status, want) => {
    expect(isRunActive({ status })).toBe(want)
  })
})

describe('useStartGeneration', () => {
  it('resolves started on 202 and invalidates the runs list', async () => {
    client.POST.mockResolvedValue({
      data: { id: 'r', status: 'queued' },
      response: new Response(),
    })
    const { queryClient, wrapper } = setup()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const { result } = renderHook(() => useStartGeneration(), { wrapper })

    await act(async () => {
      await expect(result.current.mutateAsync()).resolves.toEqual({
        outcome: 'started',
      })
    })

    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['admin', 'runs'] })
  })

  it('treats a 409 as already-active rather than an error, and still refreshes runs', async () => {
    client.POST.mockResolvedValue(problemDetail(409))
    const { queryClient, wrapper } = setup()
    const invalidate = vi.spyOn(queryClient, 'invalidateQueries')
    const { result } = renderHook(() => useStartGeneration(), { wrapper })

    await act(async () => {
      await expect(result.current.mutateAsync()).resolves.toEqual({
        outcome: 'already-active',
      })
    })

    expect(result.current.isError).toBe(false)
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['admin', 'runs'] })
  })

  it('rejects on other failures', async () => {
    client.POST.mockResolvedValue(problemDetail(500))
    const { wrapper } = setup()
    const { result } = renderHook(() => useStartGeneration(), { wrapper })

    await act(async () => {
      await expect(result.current.mutateAsync()).rejects.toMatchObject({
        status: 500,
      })
    })
  })
})
