import { Group, Panel, Separator, usePanelRef } from 'react-resizable-panels'
import { useState } from 'react'
import type { ProblemFile, SubmissionResult } from '@/lib/types'
import { useEditorSettings } from '@/hooks/useEditorSettings'
import { Sidebar } from './Sidebar'
import { EditorPanel } from './EditorPanel'
import { ResultsDrawer } from './ResultsDrawer'

type SidebarView = 'problem' | 'explorer'

interface WorkspaceLayoutProps {
  files: ProblemFile[]
  specContent: string
  activeFile: string
  fileContents: Record<string, string>
  sidebarView: SidebarView
  submissionResult: SubmissionResult | null
  isSubmitting: boolean
  resultsOpen: boolean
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

    <Group orientation="horizontal">

      <Panel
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
        />
      </Panel>

      <Separator className="w-1 shrink-0 cursor-col-resize bg-border transition-colors hover:bg-ring" />

      <Panel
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
      </Panel>
    </Group>
  )
}
