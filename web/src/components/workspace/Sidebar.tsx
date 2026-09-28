import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { ChevronLeft } from 'lucide-react'
import { cn } from '@/lib/utils'
import type { ProblemFile } from '@/lib/types'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { FileExplorer } from './FileExplorer'
import {
  SubmissionHistory,
  type SubmissionHistoryProps,
} from './SubmissionHistory'

export type SidebarView = 'problem' | 'explorer' | 'history'

const VIEW_LABELS: Record<SidebarView, string> = {
  problem: 'Problem',
  explorer: 'Files',
  history: 'History',
}

interface SidebarProps {
  view: SidebarView
  onViewChange: (view: SidebarView) => void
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
  specContent,
  files,
  activeFile,
  onFileSelect,
  onToggleCollapse,
  history,
}: SidebarProps) {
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
          {(Object.keys(VIEW_LABELS) as SidebarView[]).map((value) => (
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
        <ScrollArea
          className="h-full"
          viewportProps={{ 'data-testid': 'problem-pane' }}
        >
          <div
            className={cn(
              'prose prose-sm dark:prose-invert max-w-none px-4 py-4',
              // Scale headings for sidebar — article defaults are too large
              '[&_h1]:mt-0 [&_h1]:mb-3 [&_h1]:text-base [&_h1]:font-bold [&_h1]:leading-snug',
              '[&_h2]:mt-5 [&_h2]:mb-2 [&_h2]:text-sm [&_h2]:font-semibold',
              '[&_h3]:mt-4 [&_h3]:mb-1 [&_h3]:text-xs [&_h3]:font-semibold [&_h3]:text-foreground/80',
              // Long code in headings (function signatures) should word-wrap
              '[&_h3_code]:break-all [&_h3_code]:font-normal',
              // Tighter paragraph and list rhythm
              '[&_p]:my-2 [&_p]:leading-relaxed',
              '[&_li]:my-1.5 [&_li]:leading-relaxed',
              // Inline code as a subtle chip: drop typography's literal backticks
              // and bold weight, and let long signatures wrap
              '[&_:not(pre)>code]:rounded [&_:not(pre)>code]:bg-muted [&_:not(pre)>code]:px-1 [&_:not(pre)>code]:py-0.5',
              '[&_:not(pre)>code]:text-[0.8em] [&_:not(pre)>code]:font-normal [&_:not(pre)>code]:break-words [&_:not(pre)>code]:box-decoration-clone',
              '[&_:not(pre)>code]:before:content-none [&_:not(pre)>code]:after:content-none',
              // Compact tables
              '[&_table]:text-xs',
            )}
          >
            <ReactMarkdown remarkPlugins={[remarkGfm]}>
              {specContent}
            </ReactMarkdown>
          </div>
        </ScrollArea>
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
