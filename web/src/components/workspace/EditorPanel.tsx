import Editor, { type OnMount } from '@monaco-editor/react'
import { useEffect, useRef } from 'react'
import { cn } from '@/lib/utils'
import type { ProblemFile } from '@/lib/types'
import type { EditorSettings } from '@/hooks/useEditorSettings'
import { useTheme } from '@/hooks/useTheme'
import { ScrollArea } from '@/components/ui/scroll-area'
import { SettingsPopover } from './SettingsPopover'

// `monaco-editor` is only a peer of @monaco-editor/react and is not installed,
// so the instance type is derived from the mount callback we already import.
type CodeEditor = Parameters<OnMount>[0]

interface EditorPanelProps {
  files: ProblemFile[]
  activeFile: string
  fileContents: Record<string, string>
  isRunning: boolean
  isSubmitting: boolean
  sidebarCollapsed: boolean
  settings: EditorSettings
  onFileSelect: (path: string) => void
  onFileChange: (path: string, value: string) => void
  onRun: () => void
  onSubmit: () => void
  onExpandSidebar: () => void
  onSettingsChange: (patch: Partial<EditorSettings>) => void
}

export function EditorPanel({
  files,
  activeFile,
  fileContents,
  isRunning,
  isSubmitting,
  sidebarCollapsed,
  settings,
  onFileSelect,
  onFileChange,
  onRun,
  onSubmit,
  onExpandSidebar,
  onSettingsChange,
}: EditorPanelProps) {
  // Disable both actions while either is in flight so a candidate can't fire a
  // second grade — or a Submit — on top of one already running.
  const isBusy = isRunning || isSubmitting
  // source = reference solution — hidden from candidates; spec and problem =
  // rendered in sidebar
  const editorFiles = files.filter(
    (f) => f.role !== 'spec' && f.role !== 'source' && f.role !== 'problem',
  )
  const activeFileMeta = editorFiles.find((f) => f.path === activeFile)
  const isReadOnly = activeFileMeta?.role === 'test'

  const { theme } = useTheme()

  const editorRef = useRef<CodeEditor | null>(null)
  const handleMount: OnMount = (e) => {
    editorRef.current = e
  }

  // Drive file switching imperatively — value prop is unreliable after mount.
  useEffect(() => {
    const e = editorRef.current
    if (!e) return
    const incoming = fileContents[activeFile] ?? ''
    if (e.getValue() !== incoming) e.setValue(incoming)
    e.updateOptions({ readOnly: isReadOnly })
  }, [activeFile]) // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      {/* Tab bar */}
      <div className="relative z-10 flex shrink-0 items-center border-b bg-muted/30">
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

        <ScrollArea scrollbars="horizontal" className="min-w-0 flex-1">
          <div className="flex items-center">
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
        </ScrollArea>

        <SettingsPopover settings={settings} onChange={onSettingsChange} />

        {/* Run Tests iterates (ephemeral); Submit finalizes (persists + can
            mark the problem completed). Submit is the primary action, so Run
            reads as the quieter, secondary one. */}
        <button
          type="button"
          disabled={isBusy}
          onClick={onRun}
          className={cn(
            'ml-2 shrink-0 rounded-md border px-3 py-1.5 text-xs font-medium transition-colors',
            isBusy
              ? 'cursor-not-allowed border-border bg-muted text-muted-foreground'
              : 'border-border bg-background text-foreground hover:bg-muted',
          )}
        >
          {isRunning ? 'Running…' : 'Run Tests'}
        </button>

        <button
          type="button"
          disabled={isBusy}
          onClick={onSubmit}
          className={cn(
            'mx-2 shrink-0 rounded-md px-3 py-1.5 text-xs font-medium transition-colors',
            isBusy
              ? 'cursor-not-allowed bg-primary/50 text-primary-foreground'
              : 'bg-primary text-primary-foreground hover:bg-primary/90',
          )}
        >
          {isSubmitting ? 'Submitting…' : 'Submit'}
        </button>
      </div>

      {/* `relative overflow-hidden` keeps Monaco's absolutely positioned overflow
          widgets (hover cards, suggest popups) inside the editor box. */}
      <div
        data-testid="editor-pane"
        className="relative min-h-0 flex-1 overflow-hidden"
      >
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
            automaticLayout: true,
            readOnly: isReadOnly,
            fontSize: settings.fontSize,
            tabSize: settings.tabSize,
            minimap: { enabled: settings.minimap },
            lineNumbers: settings.lineNumbers,
            wordWrap: settings.wordWrap ? 'on' : 'off',
            scrollBeyondLastLine: false,
            insertSpaces: true,
            renderLineHighlight: 'line',
            cursorBlinking: 'smooth',
          }}
          theme={theme === 'dark' ? 'vs-dark' : 'light'}
        />
      </div>
    </div>
  )
}
