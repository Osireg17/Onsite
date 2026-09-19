import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { useUser } from '@clerk/react'
import {
  useProblem,
  useRunTests,
  useSubmitCode,
  useSubmissionHistory,
} from '@/lib/queries/problems'
import { loadInitialContents, useCodeDraft } from '@/hooks/useCodeDraft'
import { WorkspaceLayout } from '@/components/workspace/WorkspaceLayout'
import type { SidebarView } from '@/components/workspace/Sidebar'
import { ErrorState } from '@/components/states/ErrorState'
import { toast } from '@/components/ui/toast'
import { Spinner } from '@/components/ui/spinner'
import { ApiError } from '@/lib/api'
import type { ProblemDetail, UUID, TestRunResult } from '@/lib/types'

const SUBMISSION_ERROR_FALLBACK =
  "We couldn't submit your code. Please try again."
const SUBMISSION_ERROR_MAX_LENGTH = 160
const GRADING_TIMEOUT_ERROR = 'tests took too long to run'

function getSubmissionErrorDescription(error: unknown): string {
  if (
    error instanceof ApiError &&
    error.status === 502 &&
    error.message.trim().toLowerCase() === GRADING_TIMEOUT_ERROR
  ) {
    return 'Tests took too long to run. Please run them again.'
  }

  if (
    !(error instanceof ApiError) ||
    error.status < 400 ||
    error.status >= 500
  ) {
    return SUBMISSION_ERROR_FALLBACK
  }

  const firstLine = error.message.split(/\r?\n/, 1)[0]
  const message = firstLine.replace(/\s+/g, ' ').trim()

  if (!message || message.startsWith('<')) {
    return SUBMISSION_ERROR_FALLBACK
  }

  const characters = Array.from(message)
  if (characters.length <= SUBMISSION_ERROR_MAX_LENGTH) {
    return message
  }

  return `${characters
    .slice(0, SUBMISSION_ERROR_MAX_LENGTH - 1)
    .join('')
    .trimEnd()}…`
}

export const Route = createFileRoute('/problems/$id')({
  component: WorkspacePage,

  staticData: { fullBleed: true },
})

function WorkspacePage() {
  const { id } = Route.useParams()
  const { data: problem, isPending, isError, refetch } = useProblem(id as UUID)

  if (isPending) {
    return (
      <div
        className="flex h-full items-center justify-center gap-2 text-muted-foreground"
        role="status"
      >
        {/* The wrapper is the live region; the icon is decorative so the
            announcement is "Loading workspace…" and not "Loading loading". */}
        <Spinner aria-hidden="true" role="presentation" />
        <span className="text-sm">Loading workspace…</span>
      </div>
    )
  }

  if (isError || !problem) {
    return <ErrorState onRetry={() => void refetch()} />
  }

  return <Workspace key={problem.id} problem={problem} />
}

function Workspace({ problem }: { problem: ProblemDetail }) {
  // Rendered inside problems.tsx's <Show when="signed-in"> gate, so the user is
  // always present here; the ?? '' fallback just seeds from the server copy in
  // the impossible case that it is not.
  const { user } = useUser()
  const userId = user?.id ?? ''

  const [fileContents, setFileContents] = useState<Record<string, string>>(() =>
    loadInitialContents(userId, problem.id, problem.files),
  )
  const [activeFile, setActiveFile] = useState<string>(
    () => problem.files.find((file) => file.role === 'starter')?.path ?? '',
  )
  const [sidebarView, setSidebarView] = useState<SidebarView>('problem')
  const [submissionResult, setSubmissionResult] =
    useState<TestRunResult | null>(null)
  const [isRunning, setIsRunning] = useState(false)
  const [isSubmitting, setIsSubmitting] = useState(false)

  const [resultsOpen, setResultsOpen] = useState(false)

  const [historyPage, setHistoryPage] = useState(1)

  const { mutate: runTests } = useRunTests()
  const { mutate: submitCode } = useSubmitCode()

  const { clearForPass } = useCodeDraft({
    userId,
    problemId: problem.id,
    files: problem.files,
    fileContents,
  })

  const history = useSubmissionHistory(
    problem.id,
    historyPage,
    sidebarView === 'history',
  )

  const specContent =
    problem.files.find((file) => file.role === 'spec')?.content ?? ''

  // Only starter files are editable and sent to the server — test files are
  // read-only and already there. Shared by both Run and Submit.
  function collectStarterFiles() {
    return Object.entries(fileContents)
      .filter(([path]) => {
        const meta = problem.files.find((file) => file.path === path)
        return meta?.role === 'starter'
      })
      .map(([path, content]) => ({ path, content }))
  }

  function showGradingError(error: unknown, title: string) {
    setSubmissionResult(null)
    toast.add({
      type: 'error',
      title,
      description: getSubmissionErrorDescription(error),
    })
  }

  // Run Tests: grade and show results without saving. Nothing enters history
  // and the problem is never marked completed, even if every test passes.
  function handleRun() {
    setSubmissionResult(null)
    setIsRunning(true)
    setResultsOpen(true)

    runTests(
      { problem_id: problem.id, files: collectStarterFiles() },
      {
        onSuccess: (result) => setSubmissionResult(result),
        onError: (error) => showGradingError(error, 'Run failed'),
        onSettled: () => setIsRunning(false),
      },
    )
  }

  // Submit: grade, persist the attempt (it appears in history), and — when it
  // passes — mark the problem completed. useSubmitCode refreshes the history
  // and problems-list caches on success.
  function handleSubmit() {
    setSubmissionResult(null)
    setIsSubmitting(true)
    setResultsOpen(true)

    submitCode(
      { problem_id: problem.id, files: collectStarterFiles() },
      {
        onSuccess: (result) => {
          setSubmissionResult(result)
          setHistoryPage(1)
          // Once the candidate has a passing submission the draft is no longer
          // needed — clear it so reopening the problem shows the starter stub.
          if (result.passed) clearForPass()
        },
        onError: (error) => showGradingError(error, 'Submission failed'),
        onSettled: () => setIsSubmitting(false),
      },
    )
  }

  return (
    <div className="min-h-0 flex-1 overflow-hidden">
      <WorkspaceLayout
        files={problem.files}
        specContent={specContent}
        activeFile={activeFile}
        fileContents={fileContents}
        sidebarView={sidebarView}
        submissionResult={submissionResult}
        isRunning={isRunning}
        isSubmitting={isSubmitting}
        resultsOpen={resultsOpen}
        history={{
          data: history.data,
          isInitialLoading: history.isLoading,
          isUpdating: history.isFetching && !history.isLoading,
          hasError: history.isError,
          page: historyPage,
          onPageChange: setHistoryPage,
          onRetry: () => void history.refetch(),
        }}
        onSidebarViewChange={setSidebarView}
        onFileSelect={setActiveFile}
        onFileChange={(path, value) =>
          setFileContents((prev) => ({ ...prev, [path]: value }))
        }
        onRun={handleRun}
        onSubmit={handleSubmit}
        onResultsToggle={() => setResultsOpen((v) => !v)}
      />
    </div>
  )
}
