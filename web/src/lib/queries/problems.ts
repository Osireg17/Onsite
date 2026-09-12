import { useQuery } from '@tanstack/react-query'
import { useApiClient } from '@/lib/api'

// Mirrors server/internal/problems/repository.go's Problem struct and
// cmd/api/handlers.go's listProblemsResponse.
export interface Problem {
  id: string
  domain: string
  task_types: string
  difficulty: string
  created_at: string
}

export interface ListProblemsResponse {
  data: Problem[]
  total: number
  limit: number
  offset: number
}

export function useProblems() {
  const apiFetch = useApiClient()

  return useQuery({
    queryKey: ['problems'],
    queryFn: () => apiFetch<ListProblemsResponse>('/problems'),
  })
}
