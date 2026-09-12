import { useCallback } from 'react'
import { useAuth } from '@clerk/clerk-react'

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
      const token = await getToken()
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
