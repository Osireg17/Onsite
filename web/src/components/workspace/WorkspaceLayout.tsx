import { useState, useEffect } from 'react'
import { Group, Panel, Separator, usePanelRef } from 'react-resizable-panels'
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
  const sidebarPanelRef = usePanelRef()
  const resultsPanelRef = usePanelRef()
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)

  const showResults = isSubmitting || submissionResult !== null

  // Auto-expand results panel when a run starts
  useEffect(() => {
    if (showResults) {
      resultsPanelRef.current?.expand()
    }
  }, [showResults]) // eslint-disable-line react-hooks/exhaustive-deps

  function toggleSidebar() {
    if (sidebarCollapsed) {
      sidebarPanelRef.current?.expand()
      setSidebarCollapsed(false)
    } else {
      sidebarPanelRef.current?.collapse()
      setSidebarCollapsed(true)
    }
  }

  return (
    <Group direction="horizontal" className="h-full">
      {/* Sidebar — collapsible */}
      <Panel
        panelRef={sidebarPanelRef}
        collapsible
        collapsedSize={0}
        defaultSize={22}
        minSize={15}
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
        />
      </Panel>

      <Separator className="w-px bg-border hover:w-1 hover:bg-ring transition-all" />

      {/* Editor + Results stacked vertically */}
      <Panel defaultSize={78} minSize={30}>
        <Group direction="vertical" className="h-full">
          <Panel defaultSize={showResults ? 60 : 100} minSize={30}>
            <EditorPanel
              files={files}
              activeFile={activeFile}
              fileContents={fileContents}
              isSubmitting={isSubmitting}
              sidebarCollapsed={sidebarCollapsed}
              onFileSelect={onFileSelect}
              onFileChange={onFileChange}
              onRun={onRun}
              onExpandSidebar={toggleSidebar}
            />
          </Panel>

          {showResults && (
            <>
              <Separator className="h-px bg-border hover:h-1 hover:bg-ring transition-all" />
              <Panel
                panelRef={resultsPanelRef}
                collapsible
                collapsedSize={0}
                defaultSize={40}
                minSize={15}
              >
                <ResultsPanel result={submissionResult} isSubmitting={isSubmitting} />
              </Panel>
            </>
          )}
        </Group>
      </Panel>
    </Group>
  )
}
