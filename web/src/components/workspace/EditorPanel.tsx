import Editor from '@monaco-editor/react'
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
  const editorFiles = files.filter((f) => f.role !== 'spec')
  const activeFileMeta = editorFiles.find((f) => f.path === activeFile)
  const isReadOnly = activeFileMeta?.role === 'test'

  return (
    <div className="flex h-full flex-col overflow-hidden">
      {/* File tabs */}
      <div className="flex shrink-0 items-center gap-0 overflow-x-auto border-b bg-muted/30">
        {editorFiles.map((file) => (
          <button
            key={file.path}
            type="button"
            onClick={() => onFileSelect(file.path)}
            className={cn(
              'flex shrink-0 items-center gap-1.5 border-r px-3 py-2 text-xs font-mono transition-colors',
              activeFile === file.path
                ? 'bg-background text-foreground'
                : 'text-muted-foreground hover:bg-background/50 hover:text-foreground',
            )}
          >
            <span className="truncate max-w-[160px]">{file.path}</span>
            {file.role === 'test' && (
              <span className="text-[10px] text-amber-500">🔒</span>
            )}
          </button>
        ))}
      </div>

      {/* Monaco editor */}
      <div className="min-h-0 flex-1">
        <Editor
          height="100%"
          language="python"
          value={fileContents[activeFile] ?? ''}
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
  )
}
