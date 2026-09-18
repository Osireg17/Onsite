import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import {
  useProblem,
  useSubmitCode,
  useSubmissionHistory,
} from '@/lib/queries/problems'
import { WorkspaceLayout } from '@/components/workspace/WorkspaceLayout'
import type { SidebarView } from '@/components/workspace/Sidebar'
import { ErrorState } from '@/components/states/ErrorState'
import { toast } from '@/components/ui/toast'
import { Spinner } from '@/components/ui/spinner'
import { ApiError } from '@/lib/api'
import type { ProblemDetail, UUID, SubmissionResult } from '@/lib/types'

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
  const [fileContents, setFileContents] = useState<Record<string, string>>(() =>
    Object.fromEntries(problem.files.map((file) => [file.path, file.content])),
  )
  const [activeFile, setActiveFile] = useState<string>(
    () => problem.files.find((file) => file.role === 'starter')?.path ?? '',
  )
  const [sidebarView, setSidebarView] = useState<SidebarView>('problem')
  const [submissionResult, setSubmissionResult] =
    useState<SubmissionResult | null>(null)
  const [isSubmitting, setIsSubmitting] = useState(false)

  const [resultsOpen, setResultsOpen] = useState(false)

  const [historyPage, setHistoryPage] = useState(1)

  const { mutate: submitCode } = useSubmitCode()

  const history = useSubmissionHistory(
    problem.id,
    historyPage,
    sidebarView === 'history',
  )

  const specContent =
    problem.files.find((file) => file.role === 'spec')?.content ?? ''

  function handleRun() {
    // Collect only starter files — test files are read-only and already on the server
    const files = Object.entries(fileContents)
      .filter(([path]) => {
        const meta = problem.files.find((file) => file.path === path)
        return meta?.role === 'starter'
      })
      .map(([path, content]) => ({ path, content }))

    setSubmissionResult(null)
    setIsSubmitting(true)
    setResultsOpen(true)

    submitCode(
      { problem_id: problem.id, files },
      {
        onSuccess: (result) => {
          setSubmissionResult(result)
          setHistoryPage(1)
        },
        onError: (error) => {
          setSubmissionResult(null)

          toast.add({
            type: 'error',
            title: 'Submission failed',
            description: getSubmissionErrorDescription(error),
          })
        },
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
        onResultsToggle={() => setResultsOpen((v) => !v)}
      />
    </div>
  )
}
