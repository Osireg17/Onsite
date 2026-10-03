import { ChevronLeft } from 'lucide-react'
import type { ProblemFile } from '@/lib/types'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { FileExplorer } from './FileExplorer'
import { MarkdownPane } from './MarkdownPane'
import {
  SubmissionHistory,
  type SubmissionHistoryProps,
} from './SubmissionHistory'

export type SidebarView = 'problem' | 'readme' | 'explorer' | 'history'

const VIEW_LABELS: Record<SidebarView, string> = {
  problem: 'Problem',
  readme: 'README',
  explorer: 'Files',
  history: 'History',
}

interface SidebarProps {
  view: SidebarView
  onViewChange: (view: SidebarView) => void
  /** What to do — the candidate-facing task. Empty for problems generated
   *  before problem statements existed; the Problem tab is hidden then. */
  problemContent: string
  /** The README: documents the API, not the task. */
  specContent: string
  files: ProblemFile[]
  activeFile: string
  onFileSelect: (path: string) => void
  isCollapsed: boolean
  onToggleCollapse: () => void
  /** Grouped rather than spread as seven props, which this layer only relays. */
  history: SubmissionHistoryProps
}

export function Sidebar({
  view,
  onViewChange,
  problemContent,
  specContent,
  files,
  activeFile,
  onFileSelect,
  onToggleCollapse,
  history,
}: SidebarProps) {
  const views = (Object.keys(VIEW_LABELS) as SidebarView[]).filter(
    (value) => value !== 'problem' || problemContent !== '',
  )

  return (
    <Tabs
      value={view}
      onValueChange={(value) => onViewChange(value as SidebarView)}
      className="flex h-full min-h-0 flex-col gap-0 overflow-hidden bg-muted/20"
    >
      <div className="flex shrink-0 items-center border-b bg-background/60">
        <TabsList
          variant="line"
          className="h-9 flex-1 justify-start rounded-none bg-transparent p-0"
        >
          {views.map((value) => (
            <TabsTrigger key={value} value={value} className="text-xs">
              {VIEW_LABELS[value]}
            </TabsTrigger>
          ))}
        </TabsList>

        <Button
          type="button"
          variant="ghost"
          size="icon"
          title="Collapse sidebar"
          onClick={onToggleCollapse}
          className="size-9 shrink-0 rounded-none text-muted-foreground"
        >
          <ChevronLeft />
        </Button>
      </div>

      <TabsContent
        value="problem"
        className="min-h-0 flex-1 overflow-hidden text-inherit"
      >
        <MarkdownPane content={problemContent} testId="problem-pane" />
      </TabsContent>

      <TabsContent
        value="readme"
        className="min-h-0 flex-1 overflow-hidden text-inherit"
      >
        <MarkdownPane content={specContent} testId="readme-pane" />
      </TabsContent>

      <TabsContent
        value="explorer"
        className="min-h-0 flex-1 overflow-hidden text-inherit"
      >
        <ScrollArea className="h-full">
          <FileExplorer
            files={files}
            activeFile={activeFile}
            onFileSelect={onFileSelect}
          />
        </ScrollArea>
      </TabsContent>

      <TabsContent
        value="history"
        className="min-h-0 flex-1 overflow-hidden text-inherit"
      >
        <SubmissionHistory {...history} />
      </TabsContent>
    </Tabs>
  )
}
