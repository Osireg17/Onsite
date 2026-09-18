import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ClerkOfflineError } from '@clerk/react/errors'
import { useApiClient } from './api'

const { mockGetToken } = vi.hoisted(() => ({
  mockGetToken: vi.fn(),
}))

vi.mock('@clerk/react', () => ({
  useAuth: () => ({ getToken: mockGetToken }),
}))

describe('useApiClient', () => {
  beforeEach(() => {
    mockGetToken.mockReset()
    vi.stubGlobal('fetch', vi.fn())
  })

  it('does not send an unauthenticated request when Clerk is offline', async () => {
    mockGetToken.mockRejectedValue(new ClerkOfflineError('offline'))
    const { result } = renderHook(() => useApiClient())

    await expect(act(() => result.current('/problems'))).rejects.toMatchObject({
      status: 0,
      message:
        'Unable to authenticate while offline. Check your connection and try again.',
    })
    expect(fetch).not.toHaveBeenCalled()
  })

  it('attaches the current Clerk token to API requests', async () => {
    mockGetToken.mockResolvedValue('session-token')
    vi.mocked(fetch).mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), {
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    const { result } = renderHook(() => useApiClient())

    await act(() => result.current<{ ok: boolean }>('/problems'))

    expect(fetch).toHaveBeenCalledWith(expect.stringContaining('/problems'), {
      headers: { Authorization: 'Bearer session-token' },
    })
  })
})
