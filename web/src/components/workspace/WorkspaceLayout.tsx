import { Group, Panel, Separator } from 'react-resizable-panels'
import type { ProblemFile, SubmissionResult } from '@/lib/types'
import { Sidebar } from './Sidebar'
import { EditorPanel } from './EditorPanel'
import { ResultsPanel } from './ResultsPanel'

type SidebarView = 'problem' | 'explorer'

interface WorkspaceLayoutProps {
  files: ProblemFile[]
  specContent: string
  activeFile: string
  fileContents: Record<string, string>
  sidebarView: SidebarView
  submissionResult: SubmissionResult | null
  isSubmitting: boolean
  onSidebarViewChange: (view: SidebarView) => void
  onFileSelect: (path: string) => void
  onFileChange: (path: string, value: string) => void
  onRun: () => void
}

export function WorkspaceLayout({
  files,
  specContent,
  activeFile,
  fileContents,
  sidebarView,
  submissionResult,
  isSubmitting,
  onSidebarViewChange,
  onFileSelect,
  onFileChange,
  onRun,
}: WorkspaceLayoutProps) {
  const showResults = isSubmitting || submissionResult !== null

  return (
    <Group direction="horizontal" className="h-full">
      <Panel defaultSize={22} minSize={15}>
        <Sidebar
          view={sidebarView}
          onViewChange={onSidebarViewChange}
          specContent={specContent}
          files={files}
          activeFile={activeFile}
          onFileSelect={onFileSelect}
        />
      </Panel>

      <Separator className="w-px bg-border hover:w-1 hover:bg-ring transition-all" />

      <Panel defaultSize={showResults ? 52 : 78} minSize={30}>
        <EditorPanel
          files={files}
          activeFile={activeFile}
          fileContents={fileContents}
          isSubmitting={isSubmitting}
          onFileSelect={onFileSelect}
          onFileChange={onFileChange}
          onRun={onRun}
        />
      </Panel>

      {showResults && (
        <>
          <Separator className="w-px bg-border hover:w-1 hover:bg-ring transition-all" />
          <Panel defaultSize={26} minSize={18}>
            <ResultsPanel result={submissionResult} isSubmitting={isSubmitting} />
          </Panel>
        </>
      )}
    </Group>
  )
}
