import { useCallback } from 'react'
import { useAuth } from '@clerk/react'
import { ClerkOfflineError } from '@clerk/react/errors'

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

/**
 * Returns a fetch function that attaches the current Clerk session JWT as a
 * Bearer token to every request. Must be called from within a component tree
 * wrapped in ClerkProvider.
 */
export function useApiClient() {
  const { getToken } = useAuth()

  return useCallback(
    async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
      let token: string | null

      try {
        token = await getToken()
      } catch (error) {
        if (ClerkOfflineError.is(error)) {
          throw new ApiError(
            0,
            'Unable to authenticate while offline. Check your connection and try again.',
          )
        }

        throw error
      }

      const res = await fetch(`${import.meta.env.VITE_API_BASE_URL}${path}`, {
        ...init,
        headers: {
          ...init?.headers,
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
      })

      if (!res.ok) {
        const body = await res.text().catch(() => '')
        throw new ApiError(res.status, body || res.statusText)
      }

      return res.json() as Promise<T>
    },
    [getToken],
  )
}
