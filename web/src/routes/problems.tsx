import { createFileRoute } from '@tanstack/react-router'
import { SignedIn, SignedOut, RedirectToSignIn } from '@clerk/clerk-react'
import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { ProblemBrowse } from '@/components/problems/ProblemBrowse'
import { useProblems } from '@/lib/queries/problems'
import {
  normalizeProblemsSearch,
  type Difficulty,
  type Domain,
} from '@/lib/problems'
import type { ListProblemsResponse } from '@/lib/queries/problems'

export const Route = createFileRoute('/problems')({
  validateSearch: normalizeProblemsSearch,
  component: ProblemsRoute,
})

function ProblemsRoute() {
  const search = normalizeProblemsSearch(Route.useSearch())
  const navigate = Route.useNavigate()

  return (
    <>
      <SignedIn>
        <ProblemsList
          search={search}
          navigate={(nextSearch, replace = false) =>
            void navigate({ search: nextSearch, replace })
          }
        />
      </SignedIn>
      <SignedOut>
        <RedirectToSignIn />
      </SignedOut>
    </>
  )
}

interface ProblemsListProps {
  search: ReturnType<typeof normalizeProblemsSearch>
  navigate: (
    search: ReturnType<typeof normalizeProblemsSearch>,
    replace?: boolean,
  ) => void
}

function ProblemsList({ search, navigate }: ProblemsListProps) {
  const currentPage = search.page ?? 1
  const queryClient = useQueryClient()
  const query = useProblems({
    difficulty: search.difficulty,
    domain: search.domain,
    page: currentPage,
  })
  const previousData = queryClient
    .getQueryCache()
    .findAll({ queryKey: ['problems'] })
    .reduce<{ data?: ListProblemsResponse; updatedAt: number }>(
      (mostRecent, cachedQuery) => {
        if (
          cachedQuery.state.data &&
          cachedQuery.state.dataUpdatedAt > mostRecent.updatedAt
        ) {
          return {
            data: cachedQuery.state.data as ListProblemsResponse,
            updatedAt: cachedQuery.state.dataUpdatedAt,
          }
        }
        return mostRecent
      },
      { updatedAt: 0 },
    ).data
  const displayData = query.data ?? previousData

  useEffect(() => {
    if (!query.data || query.isPlaceholderData || query.data.total === 0) {
      return
    }

    const lastPage = Math.ceil(query.data.total / query.data.limit)
    if (currentPage > lastPage) {
      navigate(
        {
          ...search,
          page: lastPage > 1 ? lastPage : undefined,
        },
        true,
      )
    }
  }, [currentPage, navigate, query.data, query.isPlaceholderData, search])

  const updateFilters = (difficulty?: Difficulty, domain?: Domain) => {
    navigate({ difficulty, domain })
  }

  return (
    <ProblemBrowse
      search={search}
      data={displayData}
      isInitialLoading={query.isPending && !displayData}
      isUpdating={query.isFetching}
      hasRefreshError={query.isError && Boolean(displayData)}
      onDifficultyChange={(difficulty) =>
        updateFilters(difficulty, search.domain)
      }
      onDomainChange={(domain) => updateFilters(search.difficulty, domain)}
      onPageChange={(page) =>
        navigate({
          ...search,
          page: page > 1 ? page : undefined,
        })
      }
      onClearFilters={() => navigate({})}
      onRetry={() => void query.refetch()}
    />
  )
}
