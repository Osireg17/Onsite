import { createFileRoute } from '@tanstack/react-router'
import { useRef, useState, useEffect } from 'react'
import { useProblem, useSubmitCode } from '@/lib/queries/problems'
import { WorkspaceLayout } from '@/components/workspace/WorkspaceLayout'
import { ErrorState } from '@/components/states/ErrorState'
import type { UUID, SubmissionResult } from '@/lib/types'

export const Route = createFileRoute('/problems/$id')({
  component: WorkspacePage,
})

function WorkspacePage() {
  const { id } = Route.useParams()
  const { data: problem, isPending, isError, refetch } = useProblem(id as UUID)

  const [fileContents, setFileContents] = useState<Record<string, string>>({})
  const [activeFile, setActiveFile] = useState<string>('')
  const [sidebarView, setSidebarView] = useState<'problem' | 'explorer'>('problem')
  const [submissionResult, setSubmissionResult] = useState<SubmissionResult | null>(null)
  const [isSubmitting, setIsSubmitting] = useState(false)

  const { mutate: submitCode } = useSubmitCode()
  // Track which problem id has been initialized so that navigating from
  // /problems/a → /problems/b reinitializes with the new problem's files.
  const initializedId = useRef<string | null>(null)
  // Always holds the current route id so callbacks from in-flight requests
  // can guard against writing back into the wrong problem's state.
  const currentId = useRef(id)
  currentId.current = id

  useEffect(() => {
    if (!problem || initializedId.current === id) return
    initializedId.current = id
    setSubmissionResult(null)
    setIsSubmitting(false)

    const contents: Record<string, string> = {}
    for (const file of problem.files) {
      contents[file.path] = file.content
    }
    setFileContents(contents)

    const firstEditable = problem.files.find((f) => f.role === 'starter')
    if (firstEditable) setActiveFile(firstEditable.path)
  }, [problem, id])

  if (isPending) {
    return (
      <div className="flex h-full items-center justify-center" role="status">
        <span className="text-sm text-muted-foreground">
          Loading workspace…
        </span>
      </div>
    )
  }

  if (isError || !problem) {
    return <ErrorState onRetry={() => void refetch()} />
  }

  const specContent =
    problem.files.find((f) => f.role === 'spec')?.content ?? ''

  function handleRun() {
    // Collect only starter files — test files are read-only and already on the server
    const files = Object.entries(fileContents)
      .filter(([path]) => {
        const meta = problem.files.find((f) => f.path === path)
        return meta?.role === 'starter'
      })
      .map(([path, content]) => ({ path, content }))

    setSubmissionResult(null)
    setIsSubmitting(true)
    const submittingId = id
    submitCode(
      { problem_id: id as UUID, files },
      {
        onSuccess: (result) => {
          if (currentId.current === submittingId) setSubmissionResult(result)
        },
        onError: () => {
          if (currentId.current === submittingId) setSubmissionResult(null)
        },
        onSettled: () => {
          if (currentId.current === submittingId) setIsSubmitting(false)
        },
      },
    )
  }

  return (
    <div className="flex-1 overflow-hidden">
      <WorkspaceLayout
        files={problem.files}
        specContent={specContent}
        activeFile={activeFile}
        fileContents={fileContents}
        sidebarView={sidebarView}
        submissionResult={submissionResult}
        isSubmitting={isSubmitting}
        onSidebarViewChange={setSidebarView}
        onFileSelect={setActiveFile}
        onFileChange={(path, value) =>
          setFileContents((prev) => ({ ...prev, [path]: value }))
        }
        onRun={handleRun}
      />
    </div>
  )
}
