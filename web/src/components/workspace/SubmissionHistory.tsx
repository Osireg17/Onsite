import { RefreshCw, TriangleAlert } from 'lucide-react'
import type { ListSubmissionsResponse } from '@/lib/types'
import { formatAbsoluteTime, formatRelativeTime } from '@/lib/time'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from '@/components/ui/empty'
import {
  Pagination,
  PaginationContent,
  PaginationItem,
  PaginationNext,
  PaginationPrevious,
} from '@/components/ui/pagination'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Spinner } from '@/components/ui/spinner'

export interface SubmissionHistoryProps {
  data?: ListSubmissionsResponse
  isInitialLoading: boolean
  isUpdating: boolean
  hasError: boolean
  page: number
  onPageChange: (page: number) => void
  onRetry: () => void
}

/**
 * The candidate's attempts at this problem, newest first.
 *
 * Presentational — the route owns the query and passes explicit state
 * booleans, matching ProblemBrowse. Deliberately compact rather than reusing
 * ErrorState/EmptyState: those are page-scale (min-h-[60svh], text-3xl) and
 * this lives in a sidebar pane that can be as narrow as 20% of the viewport.
 *
 * Shows outcome, language and timestamp only. Per-test-case results for a
 * past attempt aren't available — the history endpoint returns a flattened
 * HistoryItem and there is no per-submission detail route yet.
 */
export function SubmissionHistory({
  data,
  isInitialLoading,
  isUpdating,
  hasError,
  page,
  onPageChange,
  onRetry,
}: SubmissionHistoryProps) {
  if (isInitialLoading || (!data && !hasError)) {
    return (
      <div
        className="flex h-full items-center justify-center gap-2 text-muted-foreground"
        role="status"
      >
        <Spinner aria-hidden="true" role="presentation" />
        <span className="text-xs">Loading attempts…</span>
      </div>
    )
  }

  // A failure with nothing cached leaves the pane empty, so the error has to
  // be the whole view. A failure while a previous page is still cached is
  // reported inline below instead, keeping those results on screen.
  if (!data) {
    return (
      <Empty className="h-full justify-center gap-3 p-4">
        <EmptyHeader className="gap-1">
          <EmptyMedia variant="icon" className="mb-1">
            <TriangleAlert aria-hidden="true" />
          </EmptyMedia>
          <EmptyTitle className="text-xs">
            Couldn&apos;t load your attempts
          </EmptyTitle>
          <EmptyDescription className="text-xs">
            Your submitted code is safe — this is only the history list.
          </EmptyDescription>
        </EmptyHeader>
        <Button type="button" variant="outline" size="sm" onClick={onRetry}>
          <RefreshCw aria-hidden="true" />
          Try again
        </Button>
      </Empty>
    )
  }

  if (data.total === 0) {
    return (
      <Empty className="h-full justify-center p-4">
        <EmptyHeader className="gap-1">
          <EmptyTitle className="text-xs">No attempts yet</EmptyTitle>
          <EmptyDescription className="text-xs">
            Run the tests and your submissions will show up here.
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    )
  }

  // The server owns the page size: it clamps limit to 1..100, so the count
  // comes from the limit it echoed back, not from what we asked for.
  const totalPages = Math.max(1, Math.ceil(data.total / data.limit))
  const now = new Date()

  return (
    <div className="flex h-full flex-col overflow-hidden">
      <div className="flex shrink-0 items-center justify-between gap-2 border-b px-3 py-2">
        <span className="text-xs text-muted-foreground">
          {data.total} {data.total === 1 ? 'attempt' : 'attempts'}
        </span>
        {isUpdating ? (
          <span className="text-xs text-muted-foreground" role="status">
            Updating…
          </span>
        ) : null}
      </div>

      {hasError ? (
        <div
          className="flex shrink-0 items-center justify-between gap-2 border-b bg-destructive/10 px-3 py-2 text-xs text-destructive"
          role="alert"
        >
          <span>Couldn&apos;t refresh.</span>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="h-6 px-2 text-xs"
            onClick={onRetry}
          >
            Retry
          </Button>
        </div>
      ) : null}

      <ScrollArea
        className="min-h-0 flex-1"
        viewportProps={{ 'data-testid': 'history-list' }}
      >
        <ul className="divide-y">
          {data.data.map((item, index) => (
            <AttemptRow
              key={item.id}
              attemptNumber={data.total - data.offset - index}
              passed={item.passed}
              language={item.language}
              createdAt={item.created_at}
              now={now}
            />
          ))}
        </ul>
      </ScrollArea>

      {totalPages > 1 ? (
        <Pagination
          aria-label="Attempt pages"
          className="shrink-0 border-t px-2 py-1.5"
        >
          <PaginationContent className="w-full items-center justify-between gap-1">
            <PaginationItem>
              {/* Icon-only: the pane can be ~250px wide, which "Previous"
                  and "Next" labels would overflow. The aria-label carries
                  the name. */}
              <PaginationPrevious
                text=""
                size="icon"
                className="pl-0!"
                disabled={page <= 1 || isUpdating}
                onClick={() => onPageChange(page - 1)}
              />
            </PaginationItem>
            <PaginationItem className="text-xs text-muted-foreground">
              Page {page} of {totalPages}
            </PaginationItem>
            <PaginationItem>
              <PaginationNext
                text=""
                size="icon"
                className="pr-0!"
                disabled={page >= totalPages || isUpdating}
                onClick={() => onPageChange(page + 1)}
              />
            </PaginationItem>
          </PaginationContent>
        </Pagination>
      ) : null}
    </div>
  )
}

interface AttemptRowProps {
  attemptNumber: number
  passed: boolean
  language: string
  createdAt: string
  now: Date
}

/**
 * One attempt. The number counts up from the candidate's first attempt, so
 * the list reads as a run of tries rather than a set of opaque ids — which is
 * the whole point of "did I actually improve".
 */
function AttemptRow({
  attemptNumber,
  passed,
  language,
  createdAt,
  now,
}: AttemptRowProps) {
  return (
    <li className="flex items-center gap-2 px-3 py-2 text-xs">
      <span
        aria-hidden="true"
        className={cn(
          'size-2 shrink-0 rounded-full',
          passed ? 'bg-pass' : 'bg-fail',
        )}
      />
      <span className="shrink-0 font-mono text-muted-foreground">
        #{attemptNumber}
      </span>
      <span
        className={cn(
          'shrink-0 font-medium',
          passed ? 'text-pass' : 'text-fail',
        )}
      >
        {passed ? 'Passed' : 'Failed'}
      </span>
      <Badge variant="secondary" className="shrink-0 px-1.5 py-0 text-[10px]">
        {language}
      </Badge>
      <time
        dateTime={createdAt}
        title={formatAbsoluteTime(createdAt)}
        className="ml-auto shrink-0 truncate text-muted-foreground"
      >
        {formatRelativeTime(createdAt, now)}
      </time>
    </li>
  )
}
