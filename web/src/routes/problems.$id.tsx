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
import { NotFoundState } from '@/components/states/NotFoundState'
import { ProblemUnavailableState } from '@/components/states/ProblemUnavailableState'
import { toast } from '@/components/ui/toast'
import { Spinner } from '@/components/ui/spinner'
import { ApiError } from '@/lib/api'
import { parseUUID } from '@/lib/uuid'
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
  const problemId = parseUUID(id)
  if (!problemId) return <NotFoundState />
  return <ValidWorkspacePage id={problemId} />
}

function ValidWorkspacePage({ id }: { id: UUID }) {
  const { data: problem, isPending, isError, error, refetch } = useProblem(id)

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
    if (error instanceof ApiError && error.status === 404) {
      return <NotFoundState />
    }
    if (error instanceof ApiError && error.status === 409) {
      return <ProblemUnavailableState />
    }
    return <ErrorState onRetry={() => void refetch()} />
  }

  const firstStarter = problem.files.find((file) => file.role === 'starter')
  if (!firstStarter) {
    return <ProblemUnavailableState />
  }

  return (
    <Workspace
      key={id}
      problemId={id}
      problem={problem}
      initialFilePath={firstStarter.path}
    />
  )
}

function Workspace({
  problemId,
  problem,
  initialFilePath,
}: {
  problemId: UUID
  problem: ProblemDetail
  initialFilePath: string
}) {
  // Rendered inside problems.tsx's <Show when="signed-in"> gate, so the user is
  // always present here; the ?? '' fallback just seeds from the server copy in
  // the impossible case that it is not.
  const { user } = useUser()
  const userId = user?.id ?? ''

  const [fileContents, setFileContents] = useState<Record<string, string>>(() =>
    loadInitialContents(userId, problemId, problem.files),
  )
  const [activeFile, setActiveFile] = useState<string>(initialFilePath)
  // Problems generated before problem statements existed have only a README.
  const problemContent =
    problem.files.find((file) => file.role === 'problem')?.content ?? ''
  const [sidebarView, setSidebarView] = useState<SidebarView>(
    problemContent ? 'problem' : 'readme',
  )
  const [submissionResult, setSubmissionResult] =
    useState<TestRunResult | null>(null)
  const [isRunning, setIsRunning] = useState(false)
  const [isSubmitting, setIsSubmitting] = useState(false)

  const [resultsOpen, setResultsOpen] = useState(false)

  const [historyPage, setHistoryPage] = useState(1)

  const { mutate: runTests } = useRunTests()
  const { mutate: submitCode } = useSubmitCode()

  const { clearForPass, flush } = useCodeDraft({
    userId,
    problemId,
    files: problem.files,
    fileContents,
  })

  const history = useSubmissionHistory(
    problemId,
    historyPage,
    sidebarView === 'history',
  )

  const specContent =
    problem.files.find((file) => file.role === 'spec')?.content ?? ''

  // Only starter files are editable and sent to the server — test files are
  // read-only and already there. Shared by both Run and Submit.
  function collectStarterFiles() {
    return problem.files
      .filter((file) => file.role === 'starter')
      .map((file) => ({
        path: file.path,
        content: fileContents[file.path] ?? file.content,
      }))
  }

  function showGradingError(error: unknown, title: string) {
    setSubmissionResult(null)
    if (error instanceof ApiError && error.status === 401) return
    toast.add({
      type: 'error',
      title,
      description: getSubmissionErrorDescription(error),
    })
  }

  // Run Tests: grade and show results without saving. Nothing enters history
  // and the problem is never marked completed, even if every test passes.
  function handleRun() {
    const files = collectStarterFiles()
    if (files.length === 0) {
      toast.add({
        type: 'error',
        title: 'Run unavailable',
        description: 'This problem has no editable starter file.',
      })
      return
    }
    flush()
    setSubmissionResult(null)
    setIsRunning(true)
    setResultsOpen(true)

    runTests(
      { problem_id: problemId, files },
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
    const files = collectStarterFiles()
    if (files.length === 0) {
      toast.add({
        type: 'error',
        title: 'Submission unavailable',
        description: 'This problem has no editable starter file.',
      })
      return
    }
    flush()
    setSubmissionResult(null)
    setIsSubmitting(true)
    setResultsOpen(true)

    submitCode(
      { problem_id: problemId, files },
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
        problemContent={problemContent}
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
