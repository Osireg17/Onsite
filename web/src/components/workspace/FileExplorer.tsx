import { cn } from '@/lib/utils'
import type { ProblemFile, ProblemFileRole } from '@/lib/types'

const roleLabel: Record<ProblemFileRole, string> = {
  source: 'source',
  starter: 'editable',
  test: 'read-only',
  spec: 'spec',
  problem: 'problem',
}

const roleDotClass: Record<ProblemFileRole, string> = {
  source: 'bg-blue-400',
  starter: 'bg-green-400',
  test: 'bg-amber-400',
  spec: 'bg-purple-400',
  problem: 'bg-purple-400',
}

interface FileExplorerProps {
  files: ProblemFile[]
  activeFile: string
  onFileSelect: (path: string) => void
}

export function FileExplorer({
  files,
  activeFile,
  onFileSelect,
}: FileExplorerProps) {
  // source = reference solution (answer key) — never shown to candidates;
  // spec and problem are rendered as docs in the sidebar, not opened as files
  const visible = files.filter(
    (f) => f.role !== 'spec' && f.role !== 'source' && f.role !== 'problem',
  )

  return (
    <ul className="space-y-0.5 p-2">
      {visible.map((file) => (
        <li key={file.path}>
          <button
            type="button"
            onClick={() => onFileSelect(file.path)}
            className={cn(
              'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs font-mono transition-colors',
              activeFile === file.path
                ? 'bg-accent text-accent-foreground'
                : 'text-muted-foreground hover:bg-accent/50 hover:text-foreground',
            )}
          >
            <span
              className={cn(
                'size-1.5 shrink-0 rounded-full',
                roleDotClass[file.role],
              )}
              aria-label={roleLabel[file.role]}
            />
            <span className="truncate">{file.path}</span>
            {file.role === 'test' && (
              <span className="ml-auto shrink-0 text-[10px] text-muted-foreground">
                read-only
              </span>
            )}
          </button>
        </li>
      ))}
    </ul>
  )
}
