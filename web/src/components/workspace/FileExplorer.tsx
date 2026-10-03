import { useState } from 'react'
import {
  ChevronDown,
  ChevronRight,
  File,
  Folder,
  FolderOpen,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import type { ProblemFile, ProblemFileRole } from '@/lib/types'

const roleLabel: Record<ProblemFileRole, string> = {
  source: 'source',
  starter: 'editable',
  test: 'read-only',
  spec: 'spec',
  problem: 'problem',
}

const roleIconClass: Record<ProblemFileRole, string> = {
  source: 'text-blue-400',
  starter: 'text-green-500',
  test: 'text-amber-500',
  spec: 'text-purple-400',
  problem: 'text-purple-400',
}

interface FolderNode {
  name: string
  path: string
  folders: FolderNode[]
  files: ProblemFile[]
}

/**
 * Groups flat file paths into a folder tree. Files keep their incoming order
 * within a folder; folders are listed before the files beside them.
 */
function buildTree(files: ProblemFile[]): FolderNode {
  const root: FolderNode = { name: '', path: '', folders: [], files: [] }
  for (const file of files) {
    const segments = file.path.split('/')
    let node = root
    for (const name of segments.slice(0, -1)) {
      const path = node.path ? `${node.path}/${name}` : name
      let child = node.folders.find((f) => f.path === path)
      if (!child) {
        child = { name, path, folders: [], files: [] }
        node.folders.push(child)
      }
      node = child
    }
    node.files.push(file)
  }
  return root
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
  const tree = buildTree(visible)

  return (
    <div className="text-sm">
      <div className="border-b px-3 py-3 text-xs font-semibold tracking-widest text-muted-foreground uppercase">
        Explorer
      </div>
      <div className="py-2">
        <FolderContents
          node={tree}
          depth={0}
          activeFile={activeFile}
          onFileSelect={onFileSelect}
        />
      </div>
    </div>
  )
}

interface FolderContentsProps {
  node: FolderNode
  depth: number
  activeFile: string
  onFileSelect: (path: string) => void
}

function FolderContents({
  node,
  depth,
  activeFile,
  onFileSelect,
}: FolderContentsProps) {
  return (
    <ul>
      {node.folders.map((folder) => (
        <FolderRow
          key={folder.path}
          folder={folder}
          depth={depth}
          activeFile={activeFile}
          onFileSelect={onFileSelect}
        />
      ))}
      {node.files.map((file) => (
        <li key={file.path}>
          <button
            type="button"
            onClick={() => onFileSelect(file.path)}
            title={file.path}
            style={{ paddingLeft: `${depth * 16 + 12}px` }}
            className={cn(
              'flex w-full items-center gap-2.5 py-2 pr-3 text-left transition-colors',
              activeFile === file.path
                ? 'bg-accent text-accent-foreground'
                : 'text-muted-foreground hover:bg-accent/50 hover:text-foreground',
            )}
          >
            <File
              className={cn('size-5 shrink-0', roleIconClass[file.role])}
              strokeWidth={1.5}
              aria-label={roleLabel[file.role]}
            />
            <span className="truncate">{file.path.split('/').pop()}</span>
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

function FolderRow({
  folder,
  depth,
  activeFile,
  onFileSelect,
}: Omit<FolderContentsProps, 'node'> & { folder: FolderNode }) {
  const [open, setOpen] = useState(true)
  const Chevron = open ? ChevronDown : ChevronRight
  const FolderIcon = open ? FolderOpen : Folder

  return (
    <li>
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        style={{ paddingLeft: `${depth * 16 + 8}px` }}
        className="flex w-full items-center gap-2 py-2 pr-3 text-left text-foreground transition-colors hover:bg-accent/50"
      >
        <Chevron
          className="size-4 shrink-0 text-muted-foreground"
          strokeWidth={1.5}
        />
        <FolderIcon
          className="size-5 shrink-0 text-amber-500"
          strokeWidth={1.5}
        />
        <span className="truncate">{folder.name}</span>
      </button>
      {open && (
        <div className="relative">
          <span
            aria-hidden
            className="absolute inset-y-0 w-px bg-border"
            style={{ left: `${depth * 16 + 16}px` }}
          />
          <FolderContents
            node={folder}
            depth={depth + 1}
            activeFile={activeFile}
            onFileSelect={onFileSelect}
          />
        </div>
      )}
    </li>
  )
}
