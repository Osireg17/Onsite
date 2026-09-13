import ReactMarkdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { cn } from '@/lib/utils'
import type { ProblemFile } from '@/lib/types'
import { FileExplorer } from './FileExplorer'

type SidebarView = 'problem' | 'explorer'

interface SidebarProps {
  view: SidebarView
  onViewChange: (view: SidebarView) => void
  specContent: string
  files: ProblemFile[]
  activeFile: string
  onFileSelect: (path: string) => void
}

export function Sidebar({
  view,
  onViewChange,
  specContent,
  files,
  activeFile,
  onFileSelect,
}: SidebarProps) {
  return (
    <div className="flex h-full flex-col overflow-hidden border-r">
      <div className="flex shrink-0 border-b">
        {(['problem', 'explorer'] as const).map((v) => (
          <button
            key={v}
            type="button"
            onClick={() => onViewChange(v)}
            className={cn(
              'flex-1 py-2 text-xs font-medium capitalize transition-colors',
              view === v
                ? 'border-b-2 border-foreground text-foreground'
                : 'text-muted-foreground hover:text-foreground',
            )}
          >
            {v}
          </button>
        ))}
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {view === 'problem' ? (
          <div className="prose prose-sm dark:prose-invert max-w-none p-4 text-sm">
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
      </div>
    </div>
  )
}
