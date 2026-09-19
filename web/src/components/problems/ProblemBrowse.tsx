import { Link } from '@tanstack/react-router'
import { CircleCheck } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Alert, AlertAction, AlertDescription } from '@/components/ui/alert'
import { Spinner } from '@/components/ui/spinner'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import {
  Pagination,
  PaginationContent,
  PaginationItem,
  PaginationNext,
  PaginationPrevious,
} from '@/components/ui/pagination'
import { EmptyState } from '@/components/states/EmptyState'
import { ErrorState } from '@/components/states/ErrorState'
import type { ListProblemsResponse } from '@/lib/queries/problems'
import {
  DIFFICULTIES,
  DOMAINS,
  getDomainLabel,
  getTaskTypeLabels,
  type Difficulty,
  type Domain,
  type ProblemsSearch,
} from '@/lib/problems'
import { cn } from '@/lib/utils'

interface ProblemBrowseProps {
  search: ProblemsSearch
  data?: ListProblemsResponse
  isInitialLoading: boolean
  isUpdating: boolean
  hasRefreshError: boolean
  onDifficultyChange: (difficulty?: Difficulty) => void
  onDomainChange: (domain?: Domain) => void
  onPageChange: (page: number) => void
  onClearFilters: () => void
  onRetry: () => void
}

const difficultyOptions: Array<{
  value?: Difficulty
  label: string
}> = [
  { label: 'All' },
  ...DIFFICULTIES.map((difficulty) => ({
    value: difficulty,
    label: difficulty[0].toUpperCase() + difficulty.slice(1),
  })),
]

const difficultyBadgeClasses: Record<Difficulty, string> = {
  easy: 'border-difficulty-easy/30 bg-difficulty-easy/10 text-difficulty-easy',
  medium:
    'border-difficulty-medium/30 bg-difficulty-medium/10 text-difficulty-medium',
  hard: 'border-difficulty-hard/30 bg-difficulty-hard/10 text-difficulty-hard',
}

function pluralizeProblems(total: number): string {
  return `${total} ${total === 1 ? 'problem' : 'problems'}`
}

export function ProblemBrowse({
  search,
  data,
  isInitialLoading,
  isUpdating,
  hasRefreshError,
  onDifficultyChange,
  onDomainChange,
  onPageChange,
  onClearFilters,
  onRetry,
}: ProblemBrowseProps) {
  if (isInitialLoading) {
    return (
      <div
        className="flex min-h-64 items-center justify-center gap-2 p-8 text-muted-foreground"
        role="status"
      >
        <Spinner aria-hidden="true" role="presentation" />
        <span className="text-sm">Loading problems…</span>
      </div>
    )
  }

  if (!data) {
    return <ErrorState onRetry={onRetry} />
  }

  const currentPage = search.page ?? 1
  const totalPages = Math.max(1, Math.ceil(data.total / data.limit))
  const hasFilters = Boolean(search.difficulty || search.domain)

  return (
    <div className="mx-auto w-full max-w-5xl px-4 py-8 sm:px-6 sm:py-12">
      <header className="mb-8">
        <h1 className="text-3xl font-semibold tracking-tight">
          Problem library
        </h1>
        <p className="mt-2 max-w-2xl text-muted-foreground">
          Practice against ready-to-run, quality-checked codebases.
        </p>
      </header>

      <section
        aria-label="Problem filters"
        className="mb-6 flex flex-col gap-5 rounded-xl border bg-card p-4 sm:flex-row sm:items-end sm:justify-between"
      >
        <fieldset>
          <legend className="mb-2 text-sm font-medium">Difficulty</legend>
          <div className="flex flex-wrap gap-2">
            {difficultyOptions.map((option) => {
              const selected = search.difficulty === option.value

              return (
                <Button
                  key={option.value ?? 'all'}
                  type="button"
                  variant={selected ? 'default' : 'outline'}
                  aria-pressed={selected}
                  onClick={() => onDifficultyChange(option.value)}
                >
                  {option.label}
                </Button>
              )
            })}
          </div>
        </fieldset>

        <div className="sm:w-60">
          <label
            htmlFor="problem-domain"
            className="mb-2 block text-sm font-medium"
          >
            Domain
          </label>
          <NativeSelect
            id="problem-domain"
            className="w-full"
            value={search.domain ?? ''}
            onChange={(event) =>
              onDomainChange(
                (event.target.value || undefined) as Domain | undefined,
              )
            }
          >
            <NativeSelectOption value="">All domains</NativeSelectOption>
            {DOMAINS.map(({ value, label }) => (
              <NativeSelectOption key={value} value={value}>
                {label}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </div>
      </section>

      <section aria-busy={isUpdating} aria-live="polite">
        <div className="mb-4 flex min-h-8 flex-wrap items-center justify-between gap-3">
          <p className="text-sm text-muted-foreground">
            {pluralizeProblems(data.total)}
            {hasFilters ? ' matching your filters' : ''}
          </p>
          {isUpdating ? (
            <span className="text-sm text-muted-foreground" role="status">
              Updating…
            </span>
          ) : null}
        </div>

        {hasRefreshError ? (
          <Alert variant="destructive" className="mb-4 items-center">
            <AlertDescription>
              We couldn’t refresh these results. The previous results are still
              shown.
            </AlertDescription>
            <AlertAction>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={onRetry}
              >
                Try again
              </Button>
            </AlertAction>
          </Alert>
        ) : null}

        {data.data.length === 0 ? (
          hasFilters ? (
            <EmptyState
              title="No matching problems"
              description="Try changing or clearing your filters."
              action={
                <Button type="button" onClick={onClearFilters}>
                  Clear filters
                </Button>
              }
            />
          ) : (
            <EmptyState
              title="No problems yet"
              description="New practice problems are being prepared. Check back soon."
            />
          )
        ) : (
          <ul className="grid gap-4 sm:grid-cols-2">
            {data.data.map((problem) => {
              const difficulty = problem.difficulty as Difficulty
              // A problem generated before the title column existed and not
              // yet backfilled has title === "" — fall back to the domain
              // label so the card never shows a blank heading.
              const title = problem.title || getDomainLabel(problem.domain)

              return (
                <li key={problem.id}>
                  <Link
                    to="/problems/$id"
                    params={{ id: problem.id }}
                    className="block h-full"
                  >
                    <Card className="h-full transition-shadow hover:shadow-md">
                      <CardHeader>
                        <CardTitle>{title}</CardTitle>
                        {problem.title ? (
                          <CardDescription>
                            {getDomainLabel(problem.domain)}
                          </CardDescription>
                        ) : null}
                        <CardAction className="flex items-center gap-2">
                          {problem.solved ? (
                            <CircleCheck
                              className="size-5 shrink-0 text-pass"
                              aria-label="Completed"
                            />
                          ) : null}
                          <Badge
                            variant="outline"
                            className={cn(
                              'capitalize',
                              difficultyBadgeClasses[difficulty],
                            )}
                          >
                            {problem.difficulty}
                          </Badge>
                        </CardAction>
                      </CardHeader>
                      <CardContent>
                        <div className="flex flex-wrap gap-2">
                          {getTaskTypeLabels(problem.task_types).map(
                            (taskType) => (
                              <Badge key={taskType} variant="secondary">
                                {taskType}
                              </Badge>
                            ),
                          )}
                        </div>
                      </CardContent>
                    </Card>
                  </Link>
                </li>
              )
            })}
          </ul>
        )}

        {data.total > 0 ? (
          <Pagination aria-label="Problem pages" className="mt-8 border-t pt-6">
            <PaginationContent className="w-full justify-between gap-4">
              <PaginationItem>
                <PaginationPrevious
                  disabled={currentPage <= 1 || isUpdating}
                  onClick={() => onPageChange(currentPage - 1)}
                />
              </PaginationItem>
              <PaginationItem className="text-sm text-muted-foreground">
                Page {currentPage} of {totalPages}
              </PaginationItem>
              <PaginationItem>
                <PaginationNext
                  disabled={currentPage >= totalPages || isUpdating}
                  onClick={() => onPageChange(currentPage + 1)}
                />
              </PaginationItem>
            </PaginationContent>
          </Pagination>
        ) : null}
      </section>
    </div>
  )
}
