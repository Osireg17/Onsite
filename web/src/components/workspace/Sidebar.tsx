import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { cn } from '@/lib/utils'
import type { ProblemFile } from '@/lib/types'
import { ScrollArea } from '@/components/ui/scroll-area'
import { FileExplorer } from './FileExplorer'

type SidebarView = 'problem' | 'explorer'

interface SidebarProps {
  view: SidebarView
  onViewChange: (view: SidebarView) => void
  specContent: string
  files: ProblemFile[]
  activeFile: string
  onFileSelect: (path: string) => void
  isCollapsed: boolean
  onToggleCollapse: () => void
}

export function Sidebar({
  view,
  onViewChange,
  specContent,
  files,
  activeFile,
  onFileSelect,
  onToggleCollapse,
}: SidebarProps) {
  return (
    <div className="flex h-full flex-col overflow-hidden bg-muted/20">
      {/* Tab bar */}
      <div className="flex shrink-0 items-center border-b bg-background/60">
        {(['problem', 'explorer'] as const).map((v) => (
          <button
            key={v}
            type="button"
            onClick={() => onViewChange(v)}
            className={cn(
              'flex-1 py-2.5 text-xs font-medium capitalize transition-colors',
              view === v
                ? 'border-b-2 border-primary text-foreground'
                : 'text-muted-foreground hover:text-foreground',
            )}
          >
            {v === 'problem' ? 'Problem' : 'Files'}
          </button>
        ))}
        {/* Collapse sidebar */}
        <button
          type="button"
          onClick={onToggleCollapse}
          title="Collapse sidebar"
          className="px-2 py-2.5 text-muted-foreground hover:text-foreground transition-colors"
        >
          ‹
        </button>
      </div>

      <ScrollArea
        className="min-h-0 flex-1"
        viewportProps={{ 'data-testid': 'problem-pane' }}
      >
        {view === 'problem' ? (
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
              '[&_li]:my-0.5',
              // Compact tables
              '[&_table]:text-xs',
            )}
          >
            <ReactMarkdown remarkPlugins={[remarkGfm]}>
              {specContent}
            </ReactMarkdown>
          </div>
        ) : (
          <FileExplorer
            files={files}
            activeFile={activeFile}
            onFileSelect={onFileSelect}
          />
        )}
      </ScrollArea>
    </div>
  )
}
