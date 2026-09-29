import { describe, expect, it } from 'vitest'
import { ApiError, ApiNetworkError } from './api-error'
import { createQueryClient, shouldRetryQuery } from './query-client'

describe('query defaults', () => {
  it('does not retry client errors or cancellations', () => {
    for (const status of [400, 401, 404, 409, 429]) {
      expect(shouldRetryQuery(0, new ApiError(status, 'client error'))).toBe(
        false,
      )
    }
    expect(shouldRetryQuery(0, new DOMException('aborted', 'AbortError'))).toBe(
      false,
    )
    expect(shouldRetryQuery(0, new TypeError('application bug'))).toBe(false)
  })

  it('retries server and network errors at most three times', () => {
    for (const error of [
      new ApiError(500, 'server error'),
      new ApiNetworkError(new TypeError('network')),
    ]) {
      expect(shouldRetryQuery(0, error)).toBe(true)
      expect(shouldRetryQuery(2, error)).toBe(true)
      expect(shouldRetryQuery(3, error)).toBe(false)
    }
  })

  it('sets deliberate cache and focus defaults', () => {
    const options = createQueryClient().getDefaultOptions().queries
    expect(options?.staleTime).toBe(30 * 60 * 1000)
    expect(options?.gcTime).toBe(24 * 60 * 60 * 1000)
    expect(options?.refetchOnWindowFocus).toBe(false)
    expect(options?.retry).toBe(shouldRetryQuery)
  })
})
