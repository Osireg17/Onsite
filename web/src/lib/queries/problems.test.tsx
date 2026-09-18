import * as React from 'react'
import { renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  PROBLEMS_PAGE_SIZE,
  SUBMISSIONS_PAGE_SIZE,
  useProblem,
  useProblems,
} from './problems'
import type { UUID } from '@/lib/types'

const client = { GET: vi.fn(), POST: vi.fn() }
vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  useApiClient: () => client,
}))

const testId = '550e8400-e29b-41d4-a716-446655440000' as UUID

function wrapper() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return function Wrapper({ children }: { children: React.ReactNode }) {
    return (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    )
  }
}

beforeEach(() => {
  client.GET.mockReset()
  client.POST.mockReset()
  client.GET.mockResolvedValue({ data: {}, response: new Response() })
})

describe('useProblems', () => {
  it('requests the first unfiltered page with the fixed page size', async () => {
    const { result } = renderHook(() => useProblems({ page: 1 }), {
      wrapper: wrapper(),
    })

    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(client.GET).toHaveBeenCalledWith(
      '/problems',
      expect.objectContaining({
        params: {
          query: {
            difficulty: undefined,
            domain: undefined,
            limit: PROBLEMS_PAGE_SIZE,
            offset: 0,
          },
        },
      }),
    )
  })

  it('passes both filters and converts pages to offsets', async () => {
    const { result } = renderHook(
      () =>
        useProblems({ difficulty: 'medium', domain: 'social-media', page: 3 }),
      { wrapper: wrapper() },
    )

    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(client.GET).toHaveBeenCalledWith(
      '/problems',
      expect.objectContaining({
        params: {
          query: {
            difficulty: 'medium',
            domain: 'social-media',
            limit: PROBLEMS_PAGE_SIZE,
            offset: PROBLEMS_PAGE_SIZE * 2,
          },
        },
      }),
    )
  })

  it('surfaces an API error as a rejected query', async () => {
    client.GET.mockResolvedValue({
      error: { title: 'Internal Server Error', status: 500 },
      response: new Response(null, { status: 500 }),
    })
    const { result } = renderHook(() => useProblems({ page: 1 }), {
      wrapper: wrapper(),
    })

    await waitFor(() => expect(result.current.isError).toBe(true))
    expect(result.current.error).toMatchObject({
      name: 'ApiError',
      status: 500,
    })
  })
})

describe('useProblem', () => {
  it('requests the detail path for a given problem id', async () => {
    const { result } = renderHook(() => useProblem(testId), {
      wrapper: wrapper(),
    })

    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(client.GET).toHaveBeenCalledWith(
      '/problems/{id}',
      expect.objectContaining({ params: { path: { id: testId } } }),
    )
  })
})

describe('page sizes', () => {
  it('never send a limit the server would reject', () => {
    for (const size of [PROBLEMS_PAGE_SIZE, SUBMISSIONS_PAGE_SIZE]) {
      expect(size).toBeGreaterThanOrEqual(1)
      expect(size).toBeLessThanOrEqual(100)
    }
  })
})
