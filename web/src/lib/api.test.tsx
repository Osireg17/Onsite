import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ClerkOfflineError } from '@clerk/react/errors'
import { ApiError, unwrap, useAdminClient, useApiClient } from './api'
import { ApiNetworkError } from './api-error'

const { mockGetToken } = vi.hoisted(() => ({
  mockGetToken: vi.fn(),
}))

vi.mock('@clerk/react', () => ({
  useAuth: () => ({ getToken: mockGetToken }),
}))

function json(body: unknown, init?: ResponseInit) {
  return new Response(JSON.stringify(body), {
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
}

function sentRequest(n = 0): Request {
  return vi.mocked(fetch).mock.calls[n][0] as Request
}

describe('useApiClient', () => {
  beforeEach(() => {
    mockGetToken.mockReset()
    vi.stubGlobal('fetch', vi.fn())
    vi.stubEnv('VITE_API_BASE_URL', '/api')
  })

  afterEach(() => {
    vi.unstubAllEnvs()
  })

  it('does not send an unauthenticated request when Clerk is offline', async () => {
    mockGetToken.mockRejectedValue(new ClerkOfflineError('offline'))
    const { result } = renderHook(() => useApiClient())

    await expect(
      act(() => result.current.GET('/problems')),
    ).rejects.toMatchObject({
      status: 0,
      message:
        'Unable to authenticate while offline. Check your connection and try again.',
    })
    expect(fetch).not.toHaveBeenCalled()
  })

  it('attaches the current Clerk token to API requests', async () => {
    mockGetToken.mockResolvedValue('session-token')
    vi.mocked(fetch).mockResolvedValue(json({ data: [] }))
    const { result } = renderHook(() => useApiClient())

    await act(() => result.current.GET('/problems'))

    expect(sentRequest().headers.get('Authorization')).toBe(
      'Bearer session-token',
    )
  })

  it('sends no Authorization header when there is no session token', async () => {
    mockGetToken.mockResolvedValue(null)
    vi.mocked(fetch).mockResolvedValue(json({ data: [] }))
    const { result } = renderHook(() => useApiClient())

    await act(() => result.current.GET('/problems'))

    expect(sentRequest().headers.has('Authorization')).toBe(false)
  })

  it('resolves the relative API base URL and serializes query params', async () => {
    mockGetToken.mockResolvedValue('t')
    vi.mocked(fetch).mockResolvedValue(json({ data: [] }))
    const { result } = renderHook(() => useApiClient())

    await act(() =>
      result.current.GET('/problems', {
        params: { query: { difficulty: 'easy', limit: 20, offset: 40 } },
      }),
    )

    const url = new URL(sentRequest().url)
    expect(url.pathname).toBe('/api/problems')
    expect(url.searchParams.get('difficulty')).toBe('easy')
    expect(url.searchParams.get('limit')).toBe('20')
    expect(url.searchParams.get('offset')).toBe('40')
  })

  it('omits query params that are undefined', async () => {
    mockGetToken.mockResolvedValue('t')
    vi.mocked(fetch).mockResolvedValue(json({ data: [] }))
    const { result } = renderHook(() => useApiClient())

    await act(() =>
      result.current.GET('/problems', {
        params: { query: { difficulty: undefined, limit: 20 } },
      }),
    )

    expect(new URL(sentRequest().url).searchParams.has('difficulty')).toBe(
      false,
    )
  })

  it('encodes path parameters as one path segment', async () => {
    mockGetToken.mockResolvedValue('t')
    vi.mocked(fetch).mockResolvedValue(json({ id: 'x' }))
    const { result } = renderHook(() => useApiClient())

    // Production IDs pass parseUUID first. This deliberately invalid value
    // verifies the transport's escaping rather than the route validator.
    await act(() =>
      result.current.GET('/problems/{id}', {
        params: { path: { id: 'a/b?c' as never } },
      }),
    )

    expect(new URL(sentRequest().url).pathname).toBe('/api/problems/a%2Fb%3Fc')
  })

  it('marks a fetch failure as a network error', async () => {
    mockGetToken.mockResolvedValue('t')
    vi.mocked(fetch).mockRejectedValue(new TypeError('Failed to fetch'))
    const { result } = renderHook(() => useApiClient())

    await expect(
      act(() => result.current.GET('/problems')),
    ).rejects.toBeInstanceOf(ApiNetworkError)
  })
})

describe('useAdminClient', () => {
  beforeEach(() => {
    mockGetToken.mockReset()
    vi.stubGlobal('fetch', vi.fn())
  })

  it('targets the same-origin /admin-api proxy with the Clerk token', async () => {
    mockGetToken.mockResolvedValue('session-token')
    vi.mocked(fetch).mockResolvedValue(json({ data: [] }))
    const { result } = renderHook(() => useAdminClient())

    await act(() => result.current.GET('/runs'))

    expect(new URL(sentRequest().url).pathname).toBe('/admin-api/runs')
    expect(sentRequest().headers.get('Authorization')).toBe(
      'Bearer session-token',
    )
  })

  it('does not send an unauthenticated request when Clerk is offline', async () => {
    mockGetToken.mockRejectedValue(new ClerkOfflineError('offline'))
    const { result } = renderHook(() => useAdminClient())

    await expect(act(() => result.current.GET('/runs'))).rejects.toMatchObject({
      status: 0,
    })
    expect(fetch).not.toHaveBeenCalled()
  })
})

describe('unwrap', () => {
  it('returns the data of a successful response', () => {
    const data = { id: 1 }

    expect(unwrap({ data, response: new Response() })).toBe(data)
  })

  it('throws an ApiError carrying the status and problem+json detail', () => {
    const response = new Response(null, { status: 404 })

    expect(() =>
      unwrap({
        error: { title: 'Not Found', status: 404, detail: 'problem not found' },
        response,
      }),
    ).toThrow(
      expect.objectContaining({
        name: 'ApiError',
        status: 404,
        message: 'problem not found',
      }),
    )
  })

  it('falls back to the problem title when there is no detail', () => {
    expect(() =>
      unwrap({
        error: { title: 'Unauthorized', status: 401 },
        response: new Response(null, { status: 401 }),
      }),
    ).toThrow(expect.objectContaining({ status: 401, message: 'Unauthorized' }))
  })

  it('uses the raw text for non-JSON errors such as a proxy 502', () => {
    expect(() =>
      unwrap({
        error: '<html>Bad Gateway</html>',
        response: new Response(null, { status: 502 }),
      }),
    ).toThrow(
      expect.objectContaining({
        status: 502,
        message: '<html>Bad Gateway</html>',
      }),
    )
  })

  it('falls back to the status text when the error body is empty', () => {
    expect(() =>
      unwrap({
        error: '',
        response: new Response(null, { status: 500, statusText: 'Oops' }),
      }),
    ).toThrow(expect.objectContaining({ status: 500, message: 'Oops' }))
  })

  it('throws an instance of ApiError', () => {
    expect(() =>
      unwrap({ error: 'x', response: new Response(null, { status: 500 }) }),
    ).toThrow(ApiError)
  })
})
