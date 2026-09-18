import { usePanelRef } from 'react-resizable-panels'
import { useState } from 'react'
import type { ProblemFile, SubmissionResult } from '@/lib/types'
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
  specContent: string
  activeFile: string
  fileContents: Record<string, string>
  sidebarView: SidebarView
  submissionResult: SubmissionResult | null
  isSubmitting: boolean
  resultsOpen: boolean
  history: SubmissionHistoryProps
  onSidebarViewChange: (view: SidebarView) => void
  onFileSelect: (path: string) => void
  onFileChange: (path: string, value: string) => void
  onRun: () => void
  onResultsToggle: () => void
}

export function WorkspaceLayout({
  files,
  specContent,
  activeFile,
  fileContents,
  sidebarView,
  submissionResult,
  isSubmitting,
  resultsOpen,
  history,
  onSidebarViewChange,
  onFileSelect,
  onFileChange,
  onRun,
  onResultsToggle,
}: WorkspaceLayoutProps) {
  const sidebarPanelRef = usePanelRef()
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)
  const { settings, setSettings } = useEditorSettings()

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
          isSubmitting={isSubmitting}
          sidebarCollapsed={sidebarCollapsed}
          settings={settings}
          onFileSelect={onFileSelect}
          onFileChange={onFileChange}
          onRun={onRun}
          onExpandSidebar={toggleSidebar}
          onSettingsChange={(patch) =>
            setSettings((prev) => ({ ...prev, ...patch }))
          }
        />

        <ResultsDrawer
          result={submissionResult}
          isSubmitting={isSubmitting}
          open={resultsOpen}
          onToggle={onResultsToggle}
        />
      </ResizablePanel>
    </ResizablePanelGroup>
  )
}
