import { Group, Panel, Separator } from 'react-resizable-panels'
import type { ProblemFile } from '@/lib/types'
import { Sidebar } from './Sidebar'
import { EditorPanel } from './EditorPanel'

type SidebarView = 'problem' | 'explorer'

interface WorkspaceLayoutProps {
  files: ProblemFile[]
  specContent: string
  activeFile: string
  fileContents: Record<string, string>
  sidebarView: SidebarView
  onSidebarViewChange: (view: SidebarView) => void
  onFileSelect: (path: string) => void
  onFileChange: (path: string, value: string) => void
  resultsPanel?: React.ReactNode
}

export function WorkspaceLayout({
  files,
  specContent,
  activeFile,
  fileContents,
  sidebarView,
  onSidebarViewChange,
  onFileSelect,
  onFileChange,
  resultsPanel,
}: WorkspaceLayoutProps) {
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

      <Panel defaultSize={resultsPanel ? 52 : 78} minSize={30}>
        <EditorPanel
          files={files}
          activeFile={activeFile}
          fileContents={fileContents}
          onFileSelect={onFileSelect}
          onFileChange={onFileChange}
        />
      </Panel>

      {resultsPanel && (
        <>
          <Separator className="w-px bg-border hover:w-1 hover:bg-ring transition-all" />
          <Panel defaultSize={26} minSize={18}>
            {resultsPanel}
          </Panel>
        </>
      )}
    </Group>
  )
}
