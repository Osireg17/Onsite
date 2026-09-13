import Editor, { type OnMount } from '@monaco-editor/react'
import { useEffect, useRef, useState } from 'react'
import type { editor } from 'monaco-editor'
import { cn } from '@/lib/utils'
import type { ProblemFile } from '@/lib/types'

interface EditorPanelProps {
  files: ProblemFile[]
  activeFile: string
  fileContents: Record<string, string>
  isSubmitting: boolean
  sidebarCollapsed: boolean
  onFileSelect: (path: string) => void
  onFileChange: (path: string, value: string) => void
  onRun: () => void
  onExpandSidebar: () => void
}

export function EditorPanel({
  files,
  activeFile,
  fileContents,
  isSubmitting,
  sidebarCollapsed,
  onFileSelect,
  onFileChange,
  onRun,
  onExpandSidebar,
}: EditorPanelProps) {
  // source = reference solution — hidden from candidates; spec = rendered in sidebar
  const editorFiles = files.filter(
    (f) => f.role !== 'spec' && f.role !== 'source',
  )
  const activeFileMeta = editorFiles.find((f) => f.path === activeFile)
  const isReadOnly = activeFileMeta?.role === 'test'

  const editorRef = useRef<editor.IStandaloneCodeEditor | null>(null)
  const handleMount: OnMount = (e) => { editorRef.current = e }

  // ResizeObserver gives Monaco a concrete pixel height so it fills the panel.
  // CSS flex/percentage chains can't reliably propagate a measured height into
  // Monaco's init call — the observer fires after layout with actual pixels.
  const monacoContainerRef = useRef<HTMLDivElement>(null)
  const [monacoHeight, setMonacoHeight] = useState(0)
  useEffect(() => {
    const el = monacoContainerRef.current
    if (!el) return
    const ro = new ResizeObserver(([entry]) => {
      setMonacoHeight(entry.contentRect.height)
    })
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  // @monaco-editor/react doesn't reliably re-render when value prop changes,
  // so we drive file switching imperatively.
  useEffect(() => {
    const e = editorRef.current
    if (!e) return
    const incoming = fileContents[activeFile] ?? ''
    if (e.getValue() !== incoming) e.setValue(incoming)
    e.updateOptions({ readOnly: isReadOnly })
  }, [activeFile]) // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <div className="flex h-full flex-col overflow-hidden">
      {/* Tab bar + Run button — z-10 stays above Monaco's overlay layer */}
      <div className="relative z-10 flex shrink-0 items-center border-b bg-muted/30">
        {/* Expand sidebar button — visible only when sidebar is collapsed */}
        {sidebarCollapsed && (
          <button
            type="button"
            onClick={onExpandSidebar}
            title="Expand sidebar"
            className="border-r px-2.5 py-2.5 text-muted-foreground hover:text-foreground transition-colors"
          >
            ›
          </button>
        )}

        {/* File tabs (scrollable) */}
        <div className="flex min-w-0 flex-1 items-center overflow-x-auto">
          {editorFiles.map((file) => {
            const isActive = activeFile === file.path
            const label = file.path.split('/').pop() ?? file.path
            return (
              <button
                key={file.path}
                type="button"
                title={file.path}
                onClick={() => onFileSelect(file.path)}
                className={cn(
                  'flex shrink-0 items-center gap-2 border-r px-4 py-2.5 text-xs font-mono transition-colors',
                  isActive
                    ? 'border-b-2 border-b-primary bg-background font-medium text-foreground'
                    : 'text-muted-foreground hover:bg-background/60 hover:text-foreground',
                )}
              >
                <span>{label}</span>
                {file.role === 'test' && (
                  <span className="text-[10px] text-amber-500 opacity-70">
                    read-only
                  </span>
                )}
              </button>
            )
          })}
        </div>

        {/* Run button — pinned to the right of the tab bar */}
        <button
          type="button"
          disabled={isSubmitting}
          onClick={onRun}
          className={cn(
            'mx-3 shrink-0 rounded-md px-3 py-1.5 text-xs font-medium transition-colors',
            isSubmitting
              ? 'cursor-not-allowed bg-primary/50 text-primary-foreground'
              : 'bg-primary text-primary-foreground hover:bg-primary/90',
          )}
        >
          {isSubmitting ? 'Running…' : 'Run Tests'}
        </button>
      </div>

      {/* Monaco editor container — measured by ResizeObserver for explicit pixel height */}
      <div ref={monacoContainerRef} className="min-h-0 flex-1">
        {monacoHeight > 0 && (
          <Editor
            height={monacoHeight}
            language="python"
            defaultValue={fileContents[activeFile] ?? ''}
            onMount={handleMount}
            onChange={(value) => {
              if (!isReadOnly) {
                onFileChange(activeFile, value ?? '')
              }
            }}
            options={{
              readOnly: isReadOnly,
              fontSize: 13,
              minimap: { enabled: false },
              lineNumbers: 'on',
              wordWrap: 'off',
              scrollBeyondLastLine: false,
              tabSize: 4,
              insertSpaces: true,
              renderLineHighlight: 'line',
              cursorBlinking: 'smooth',
            }}
            theme="vs-dark"
          />
        )}
      </div>
    </div>
  )
}
