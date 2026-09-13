import Editor, { type OnMount } from '@monaco-editor/react'
import { useEffect, useRef } from 'react'
import type { editor } from 'monaco-editor'
import { cn } from '@/lib/utils'
import type { ProblemFile } from '@/lib/types'

interface EditorPanelProps {
  files: ProblemFile[]
  activeFile: string
  fileContents: Record<string, string>
  onFileSelect: (path: string) => void
  onFileChange: (path: string, value: string) => void
}

export function EditorPanel({
  files,
  activeFile,
  fileContents,
  onFileSelect,
  onFileChange,
}: EditorPanelProps) {
  // source = reference solution — hidden from candidates; spec = rendered in sidebar
  const editorFiles = files.filter(
    (f) => f.role !== 'spec' && f.role !== 'source',
  )
  const activeFileMeta = editorFiles.find((f) => f.path === activeFile)
  const isReadOnly = activeFileMeta?.role === 'test'

  const editorRef = useRef<editor.IStandaloneCodeEditor | null>(null)
  const handleMount: OnMount = (e) => { editorRef.current = e }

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
      {/* File tabs — z-10 keeps tabs above Monaco's internal overlay layer */}
      <div className="relative z-10 flex shrink-0 items-center overflow-x-auto border-b bg-muted/30">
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

      {/* Monaco editor — absolute inset-0 gives Monaco a measured pixel height */}
      <div className="relative min-h-0 flex-1">
        <div className="absolute inset-0">
        <Editor
          height="100%"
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
        </div>
      </div>
    </div>
  )
}
