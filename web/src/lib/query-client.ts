import { QueryClient } from '@tanstack/react-query'
import { ApiError, ApiNetworkError } from './api-error'

export function shouldRetryQuery(
  failureCount: number,
  error: unknown,
): boolean {
  if (failureCount >= 3) return false
  if (error instanceof ApiError) {
    return error.status >= 500 && error.status <= 599
  }
  return error instanceof ApiNetworkError
}

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: shouldRetryQuery,
        staleTime: 30 * 60 * 1000,
        gcTime: 24 * 60 * 60 * 1000,
        refetchOnWindowFocus: false,
      },
    },
  })
}
