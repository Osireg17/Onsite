import { useEffect, useRef, useState } from 'react'
import { useClerk } from '@clerk/react'
import { Navigate } from '@tanstack/react-router'
import { useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { EmptyState } from '@/components/states/EmptyState'
import { ErrorState } from '@/components/states/ErrorState'
import {
  DEFAULT_ADMIN_PAGE_SIZE,
  isForbidden,
  isRunActive,
  useAdminProblems,
  useAdminRuns,
} from '@/lib/queries/admin'
import { AdminPagination } from './AdminPagination'
import { GenerateButton } from './GenerateButton'
import { ProblemsTable } from './ProblemsTable'
import { RunsTable } from './RunsTable'

export function AdminPage() {
  const { signOut } = useClerk()
  const queryClient = useQueryClient()
  const [runsPage, setRunsPage] = useState(1)
  const [problemsPage, setProblemsPage] = useState(1)
  const [runsPageSize, setRunsPageSize] = useState(DEFAULT_ADMIN_PAGE_SIZE)
  const [problemsPageSize, setProblemsPageSize] = useState(
    DEFAULT_ADMIN_PAGE_SIZE,
  )
  const runs = useAdminRuns(runsPage, runsPageSize)
  const problems = useAdminProblems(problemsPage, problemsPageSize)

  const runActive = runs.data?.data.some(isRunActive) ?? false

  // A run that just finished may have added a problem, so refresh the corpus
  // table on the active -> idle edge instead of waiting for a manual reload.
  const wasActive = useRef(false)
  useEffect(() => {
    if (wasActive.current && !runActive) {
      void queryClient.invalidateQueries({ queryKey: ['admin', 'problems'] })
    }
    wasActive.current = runActive
  }, [runActive, queryClient])

  // Non-admins are bounced home; render nothing so no admin UI flashes first.
  if (isForbidden(runs.error) || isForbidden(problems.error)) {
    return <Navigate to="/" replace />
  }
  if (runs.isPending || problems.isPending) {
    return null
  }
  if (runs.isError || problems.isError) {
    return (
      <ErrorState
        onRetry={() => {
          void runs.refetch()
          void problems.refetch()
        }}
      />
    )
  }

  return (
    <div className="mx-auto w-full max-w-6xl space-y-10 px-6 py-10">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-2xl font-semibold">Admin</h1>
        <div className="flex items-center gap-2">
          <GenerateButton runActive={runActive} />
          <Button
            type="button"
            variant="outline"
            onClick={() => void signOut({ redirectUrl: '/admin' })}
          >
            Sign out
          </Button>
        </div>
      </header>

      <section aria-labelledby="runs-heading">
        <h2 id="runs-heading" className="mb-4 text-lg font-medium">
          Generation runs
        </h2>
        {runs.data.total > 0 ? (
          <>
            <RunsTable runs={runs.data.data} />
            <AdminPagination
              label="Run pages"
              page={runsPage}
              total={runs.data.total}
              pageSize={runsPageSize}
              busy={runs.isPlaceholderData}
              onPageChange={setRunsPage}
              onPageSizeChange={(size) => {
                setRunsPageSize(size)
                setRunsPage(1)
              }}
            />
          </>
        ) : (
          <EmptyState
            title="No runs yet"
            description="Start a generation run to see it here."
          />
        )}
      </section>

      <section aria-labelledby="problems-heading">
        <h2 id="problems-heading" className="mb-4 text-lg font-medium">
          Problems
        </h2>
        {problems.data.total > 0 ? (
          <>
            <ProblemsTable problems={problems.data.data} />
            <AdminPagination
              label="Problem pages"
              page={problemsPage}
              total={problems.data.total}
              pageSize={problemsPageSize}
              busy={problems.isPlaceholderData}
              onPageChange={setProblemsPage}
              onPageSizeChange={(size) => {
                setProblemsPageSize(size)
                setProblemsPage(1)
              }}
            />
          </>
        ) : (
          <EmptyState
            title="No problems yet"
            description="Generated problems appear here once a run succeeds."
          />
        )}
      </section>
    </div>
  )
}
