import { createFileRoute } from '@tanstack/react-router'
import { useRef, useState, useEffect } from 'react'
import { useProblem } from '@/lib/queries/problems'
import { WorkspaceLayout } from '@/components/workspace/WorkspaceLayout'
import { ErrorState } from '@/components/states/ErrorState'
import type { UUID } from '@/lib/types'

export const Route = createFileRoute('/problems/$id')({
  component: WorkspacePage,
})

function WorkspacePage() {
  const { id } = Route.useParams()
  const { data: problem, isPending, isError, refetch } = useProblem(id as UUID)

  const [fileContents, setFileContents] = useState<Record<string, string>>({})
  const [activeFile, setActiveFile] = useState<string>('')
  const [sidebarView, setSidebarView] = useState<'problem' | 'explorer'>(
    'problem',
  )
  const initialized = useRef(false)

  useEffect(() => {
    if (!problem || initialized.current) return
    initialized.current = true

    // All files go into fileContents — Monaco needs the value even for
    // read-only tabs (test files). spec files are filtered out in the editor.
    const contents: Record<string, string> = {}
    for (const file of problem.files) {
      contents[file.path] = file.content
    }
    setFileContents(contents)

    const firstEditable = problem.files.find(
      (f) => f.role === 'starter' || f.role === 'source',
    )
    if (firstEditable) setActiveFile(firstEditable.path)
  }, [problem])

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

  return (
    <div className="h-full overflow-hidden">
      <WorkspaceLayout
        files={problem.files}
        specContent={specContent}
        activeFile={activeFile}
        fileContents={fileContents}
        sidebarView={sidebarView}
        onSidebarViewChange={setSidebarView}
        onFileSelect={setActiveFile}
        onFileChange={(path, value) =>
          setFileContents((prev) => ({ ...prev, [path]: value }))
        }
      />
    </div>
  )
}
