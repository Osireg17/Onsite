import { useMemo } from 'react'
import { useAuth } from '@clerk/react'
import { ClerkOfflineError } from '@clerk/react/errors'
import createClient from 'openapi-fetch'
import type { components, paths } from './api-schema.gen'

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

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

export function useApiClient() {
  const { getToken } = useAuth()

  return useMemo(() => {
    const baseUrl = new URL(
      import.meta.env.VITE_API_BASE_URL,
      window.location.origin,
    ).href

    const client = createClient<paths>({ baseUrl })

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
    })

    return client
  }, [getToken])
}
