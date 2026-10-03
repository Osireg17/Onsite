import { usePanelRef } from 'react-resizable-panels'
import { useState } from 'react'
import type { ProblemFile, TestRunResult } from '@/lib/types'
import { useEditorSettings } from '@/hooks/useEditorSettings'
import {
  ResizableHandle,
  ResizablePanel,
  ResizablePanelGroup,
} from '@/components/ui/resizable'
import { Sidebar, type SidebarView } from './Sidebar'
import type { SubmissionHistoryProps } from './SubmissionHistory'
import { EditorPanel } from './EditorPanel'
import { ResultsDrawer } from './ResultsDrawer'

interface WorkspaceLayoutProps {
  files: ProblemFile[]
  problemContent: string
  specContent: string
  activeFile: string
  fileContents: Record<string, string>
  sidebarView: SidebarView
  submissionResult: TestRunResult | null
  isRunning: boolean
  isSubmitting: boolean
  resultsOpen: boolean
  history: SubmissionHistoryProps
  onSidebarViewChange: (view: SidebarView) => void
  onFileSelect: (path: string) => void
  onFileChange: (path: string, value: string) => void
  onRun: () => void
  onSubmit: () => void
  onResultsToggle: () => void
}

export function WorkspaceLayout({
  files,
  problemContent,
  specContent,
  activeFile,
  fileContents,
  sidebarView,
  submissionResult,
  isRunning,
  isSubmitting,
  resultsOpen,
  history,
  onSidebarViewChange,
  onFileSelect,
  onFileChange,
  onRun,
  onSubmit,
  onResultsToggle,
}: WorkspaceLayoutProps) {
  const sidebarPanelRef = usePanelRef()
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)
  const { settings, setSettings } = useEditorSettings()

  // The drawer shows "Running tests…" for either action — both grade against
  // the same suite; only persistence differs.
  const isBusy = isRunning || isSubmitting

  function toggleSidebar() {
    if (sidebarCollapsed) {
      sidebarPanelRef.current?.expand()
    } else {
      sidebarPanelRef.current?.collapse()
    }
  }

  return (
    <ResizablePanelGroup orientation="horizontal">
      <ResizablePanel
        panelRef={sidebarPanelRef}
        collapsible
        collapsedSize="0%"
        defaultSize="32%"
        minSize="20%"
        maxSize="60%"

        style={{ overflow: 'hidden' }}

        onResize={(size) => setSidebarCollapsed(size.inPixels === 0)}
      >
        <Sidebar
          view={sidebarView}
          onViewChange={onSidebarViewChange}
          problemContent={problemContent}
          specContent={specContent}
          files={files}
          activeFile={activeFile}
          onFileSelect={onFileSelect}
          isCollapsed={sidebarCollapsed}
          onToggleCollapse={toggleSidebar}
          history={history}
        />
      </ResizablePanel>

      <ResizableHandle className="w-1 shrink-0 cursor-col-resize transition-colors hover:bg-ring" />

      <ResizablePanel
        defaultSize="68%"
        minSize="30%"
        className="flex flex-col"
        style={{ overflow: 'hidden' }}
      >
        <EditorPanel
          files={files}
          activeFile={activeFile}
          fileContents={fileContents}
          isRunning={isRunning}
          isSubmitting={isSubmitting}
          sidebarCollapsed={sidebarCollapsed}
          settings={settings}
          onFileSelect={onFileSelect}
          onFileChange={onFileChange}
          onRun={onRun}
          onSubmit={onSubmit}
          onExpandSidebar={toggleSidebar}
          onSettingsChange={(patch) =>
            setSettings((prev) => ({ ...prev, ...patch }))
          }
        />

        <ResultsDrawer
          result={submissionResult}
          isSubmitting={isBusy}
          open={resultsOpen}
          onToggle={onResultsToggle}
        />
      </ResizablePanel>
    </ResizablePanelGroup>
  )
}
