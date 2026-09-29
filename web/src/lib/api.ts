import { useMemo } from 'react'
import { useAuth } from '@clerk/react'
import { ClerkOfflineError } from '@clerk/react/errors'
import createClient from 'openapi-fetch'
import type { components, paths } from './api-schema.gen'
import type { paths as adminPaths } from './admin-schema.gen'
import { useAuthRecovery } from './auth-recovery-context'
import { ApiError, ApiNetworkError } from './api-error'

export { ApiError } from './api-error'

type ProblemJSON = components['schemas']['ErrorModel']

function errorMessage(error: unknown, fallback: string): string {
  if (typeof error === 'string') {
    return error || fallback
  }
  const problem = error as ProblemJSON | undefined
  return problem?.detail || problem?.title || fallback
}

export function unwrap<T>(result: {
  data?: T
  error?: unknown
  response: Response
}): T {
  if (result.error !== undefined) {
    throw new ApiError(
      result.response.status,
      errorMessage(result.error, result.response.statusText),
    )
  }
  return result.data as T
}

// The admin service is only ever reached through the web server's same-origin
// /admin-api proxy (the Vite dev proxy mirrors it), so there is no env var.
const ADMIN_API_BASE_URL = '/admin-api'

// Builds an openapi-fetch client that attaches the current Clerk session token
// to every request. Both the candidate and admin clients share it, so the
// offline handling lives in one place.
function useAuthedClient<Paths extends object>(baseUrl: string) {
  const { getToken } = useAuth()
  const recover = useAuthRecovery()

  return useMemo(() => {
    const client = createClient<Paths>({
      baseUrl: new URL(baseUrl, window.location.origin).href,
    })

    client.use({
      async onRequest({ request }) {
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

        if (token) {
          request.headers.set('Authorization', `Bearer ${token}`)
        }
        return request
      },
      onResponse({ response }) {
        if (response.status === 401) recover?.()
      },
      onError({ error }) {
        if (error instanceof TypeError) return new ApiNetworkError(error)
      },
    })

    return client
  }, [baseUrl, getToken, recover])
}

export function useApiClient() {
  return useAuthedClient<paths>(import.meta.env.VITE_API_BASE_URL)
}

export function useAdminClient() {
  return useAuthedClient<adminPaths>(ADMIN_API_BASE_URL)
}
