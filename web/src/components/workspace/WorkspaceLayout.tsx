import { useState } from 'react'
import { Group, Panel, Separator, usePanelRef } from 'react-resizable-panels'
import type { ProblemFile, SubmissionResult } from '@/lib/types'
import { useEditorSettings } from '@/hooks/useEditorSettings'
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

// Height of the results drawer when visible — enough for ~9 test rows + header.
const RESULTS_HEIGHT = 280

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
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false)
  const { settings, setSettings } = useEditorSettings()

  const showResults = isSubmitting || submissionResult !== null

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
    <Group orientation="horizontal" className="h-full">
      {/* ── Left: problem description / file explorer ── */}
      <Panel
        panelRef={sidebarPanelRef}
        collapsible
        collapsedSize={0}
        defaultSize={30}
        minSize={18}
        className="overflow-hidden"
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

      <Separator className="w-px bg-border hover:w-1 hover:bg-ring transition-all cursor-col-resize" />

      {/* ── Right: editor on top, results drawer at bottom ──
          Uses position:absolute so the editor height adjusts reliably without
          relying on CSS percentage height chains through flex-allocated parents. */}
      <Panel defaultSize={70} minSize={30} className="relative overflow-hidden">
        {/* Editor — fills everything above the results drawer */}
        <div
          className="absolute inset-x-0 top-0 overflow-hidden transition-[bottom] duration-200"
          style={{ bottom: showResults ? RESULTS_HEIGHT : 0 }}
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
            onSettingsChange={(patch) => setSettings((prev) => ({ ...prev, ...patch }))}
          />
        </div>

        {/* Results drawer — slides up from the bottom */}
        <div
          className="absolute inset-x-0 bottom-0 overflow-hidden border-t bg-background transition-[height] duration-200"
          style={{ height: showResults ? RESULTS_HEIGHT : 0 }}
        >
          <ResultsPanel result={submissionResult} isSubmitting={isSubmitting} />
        </div>
      </Panel>
    </Group>
  )
}
