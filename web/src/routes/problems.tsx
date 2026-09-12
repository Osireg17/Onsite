import { createFileRoute } from '@tanstack/react-router'
import { SignedIn, SignedOut, RedirectToSignIn } from '@clerk/clerk-react'
import { useEffect } from 'react'
import { ProblemBrowse } from '@/components/problems/ProblemBrowse'
import { useProblems } from '@/lib/queries/problems'
import {
  normalizeProblemsSearch,
  type Difficulty,
  type Domain,
} from '@/lib/problems'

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
  const query = useProblems({
    difficulty: search.difficulty,
    domain: search.domain,
    page: currentPage,
  })

  useEffect(() => {
    if (!query.data || query.isPlaceholderData) {
      return
    }

    const lastPage = Math.max(1, Math.ceil(query.data.total / query.data.limit))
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
      data={query.data}
      isInitialLoading={query.isPending}
      isUpdating={query.isFetching}
      hasRefreshError={query.isError && Boolean(query.data)}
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
