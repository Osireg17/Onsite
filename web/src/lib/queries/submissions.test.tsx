import * as React from 'react'
import { renderHook, waitFor, act } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { useSubmissionHistory, useSubmitCode } from './problems'
import type { ListSubmissionsResponse, UUID } from '@/lib/types'

const apiFetch = vi.fn()
vi.mock('@/lib/api', () => ({
  useApiClient: () => apiFetch,
  ApiError: class ApiError extends Error {},
}))

const problemId = '550e8400-e29b-41d4-a716-446655440000' as UUID

/** How many history requests have gone out for this problem so far. */
function historyCallCount(): number {
  return apiFetch.mock.calls.filter((call) =>
    String(call[0]).startsWith(`/problems/${problemId}/submissions`),
  ).length
}

function page(overrides: Partial<ListSubmissionsResponse> = {}) {
  return {
    data: [],
    total: 0,
    limit: 20,
    offset: 0,
    ...overrides,
  } satisfies ListSubmissionsResponse
}

function wrapper() {
  // retry off so a rejected fetch surfaces immediately instead of backing off.
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return function Wrapper({ children }: { children: React.ReactNode }) {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>
  }
}

beforeEach(() => {
  apiFetch.mockReset()
})

describe('useSubmissionHistory', () => {
  it('fires no request while disabled', () => {
    renderHook(() => useSubmissionHistory(problemId, 1, false), {
      wrapper: wrapper(),
    })
    // The history tab is one of three panes; an unopened tab must not cost
    // the candidate a request on page load.
    expect(apiFetch).not.toHaveBeenCalled()
  })

  it('requests the page it was asked for', async () => {
    apiFetch.mockResolvedValue(page({ total: 45, offset: 40 }))

    const { result } = renderHook(
      () => useSubmissionHistory(problemId, 3, true),
      { wrapper: wrapper() },
    )

    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(apiFetch).toHaveBeenCalledWith(
      `/problems/${problemId}/submissions?limit=20&offset=40`,
      expect.anything(),
    )
  })

  it('caches pages separately rather than overwriting one another', async () => {
    apiFetch.mockResolvedValue(page())
    const Wrapper = wrapper()

    const first = renderHook(() => useSubmissionHistory(problemId, 1, true), {
      wrapper: Wrapper,
    })
    await waitFor(() => expect(first.result.current.isSuccess).toBe(true))

    const second = renderHook(() => useSubmissionHistory(problemId, 2, true), {
      wrapper: Wrapper,
    })
    await waitFor(() => expect(second.result.current.isSuccess).toBe(true))

    // Two distinct cache entries, so paging back doesn't refetch page 1.
    expect(apiFetch).toHaveBeenCalledTimes(2)
  })
})

describe('useSubmitCode', () => {
  it('invalidates the problem history so a new attempt appears without a reload', async () => {
    apiFetch.mockResolvedValue(page())
    const Wrapper = wrapper()

    const history = renderHook(() => useSubmissionHistory(problemId, 1, true), {
      wrapper: Wrapper,
    })
    await waitFor(() => expect(history.result.current.isSuccess).toBe(true))

    const submit = renderHook(() => useSubmitCode(), { wrapper: Wrapper })
    const callsBeforeSubmit = apiFetch.mock.calls.length

    await act(async () => {
      await submit.result.current.mutateAsync({
        problem_id: problemId,
        files: [{ path: 'src/a.py', content: 'x = 1' }],
      })
    })

    // POST /submissions, then the refetched history page.
    await waitFor(() =>
      expect(apiFetch.mock.calls.length).toBeGreaterThan(callsBeforeSubmit + 1),
    )
    expect(historyCallCount()).toBeGreaterThan(1)
  })

  it('invalidates every cached page, not just the visible one', async () => {
    apiFetch.mockResolvedValue(page())
    const Wrapper = wrapper()

    const p1 = renderHook(() => useSubmissionHistory(problemId, 1, true), {
      wrapper: Wrapper,
    })
    const p2 = renderHook(() => useSubmissionHistory(problemId, 2, true), {
      wrapper: Wrapper,
    })
    await waitFor(() => expect(p1.result.current.isSuccess).toBe(true))
    await waitFor(() => expect(p2.result.current.isSuccess).toBe(true))

    const before = historyCallCount()

    const submit = renderHook(() => useSubmitCode(), { wrapper: Wrapper })
    await act(async () => {
      await submit.result.current.mutateAsync({
        problem_id: problemId,
        files: [],
      })
    })

    // The key is ['submissions', problemId] — a prefix — so page 2's cache
    // goes stale too. Otherwise paging back would show a list missing the
    // attempt just made.
    await waitFor(() =>
      expect(historyCallCount()).toBeGreaterThanOrEqual(before + 2),
    )
  })
})
