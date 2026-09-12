import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useApiClient } from '@/lib/api'
import type { Difficulty, Domain } from '@/lib/problems'

export const PROBLEMS_PAGE_SIZE = 20

export interface ProblemListParams {
  difficulty?: Difficulty
  domain?: Domain
  page: number
}

// Mirrors server/internal/problems/repository.go's Problem struct and
// cmd/api/handlers.go's listProblemsResponse. title is "" for a problem
// generated before the title column existed and not yet backfilled (see
// migrations/000005_add_title_to_problems) — callers should fall back to
// domain in that case.
export interface Problem {
  id: string
  domain: string
  task_types: string
  difficulty: string
  title: string
  created_at: string
}

export interface ListProblemsResponse {
  data: Problem[]
  total: number
  limit: number
  offset: number
}

// Mirrors cmd/api/handlers.go's list query parameters and
// server/internal/problems/repository.go's offset pagination.
export function buildProblemsPath(params: ProblemListParams): string {
  const search = new URLSearchParams()

  if (params.difficulty) {
    search.set('difficulty', params.difficulty)
  }
  if (params.domain) {
    search.set('domain', params.domain)
  }

  search.set('limit', String(PROBLEMS_PAGE_SIZE))
  search.set('offset', String((params.page - 1) * PROBLEMS_PAGE_SIZE))

  return `/problems?${search.toString()}`
}

export function useProblems(params: ProblemListParams) {
  const apiFetch = useApiClient()

  return useQuery({
    queryKey: [
      'problems',
      params.difficulty ?? null,
      params.domain ?? null,
      params.page,
    ],
    queryFn: ({ signal }) =>
      apiFetch<ListProblemsResponse>(buildProblemsPath(params), { signal }),
    placeholderData: keepPreviousData,
  })
}
