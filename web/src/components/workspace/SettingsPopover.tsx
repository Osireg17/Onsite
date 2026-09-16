import { useState, useRef, useEffect } from 'react'
import { cn } from '@/lib/utils'
import type { EditorSettings } from '@/hooks/useEditorSettings'

interface SettingsPopoverProps {
  settings: EditorSettings
  onChange: (patch: Partial<EditorSettings>) => void
}

export function SettingsPopover({ settings, onChange }: SettingsPopoverProps) {
  const [open, setOpen] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)

  // Close on outside click
  useEffect(() => {
    if (!open) return
    function handleClick(e: MouseEvent) {
      if (!containerRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', handleClick)
    return () => document.removeEventListener('mousedown', handleClick)
  }, [open])

  return (
    <div ref={containerRef} className="relative shrink-0">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        title="Editor settings"
        className={cn(
          'flex items-center justify-center px-2.5 py-2.5 text-muted-foreground transition-colors hover:text-foreground',
          open && 'text-foreground',
        )}
      >
        {/* Gear icon — inline SVG avoids a lucide-react import */}
        <svg
          width="14"
          height="14"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden
        >
          <circle cx="12" cy="12" r="3" />
          <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
        </svg>
      </button>

      {open && (
        <div className="absolute right-0 top-full z-50 mt-1 w-52 rounded-md border bg-popover p-3 shadow-md">
          <p className="mb-3 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
            Editor settings
          </p>

          <div className="space-y-3">
            {/* Font size */}
            <Row label="Font size">
              <select
                value={settings.fontSize}
                onChange={(e) => onChange({ fontSize: Number(e.target.value) })}
                className="settings-select"
              >
                {[12, 13, 14, 15, 16, 18].map((n) => (
                  <option key={n} value={n}>
                    {n}px
                  </option>
                ))}
              </select>
            </Row>

            {/* Tab size */}
            <Row label="Tab size">
              <select
                value={settings.tabSize}
                onChange={(e) =>
                  onChange({
                    tabSize: Number(
                      e.target.value,
                    ) as EditorSettings['tabSize'],
                  })
                }
                className="settings-select"
              >
                {([2, 4, 8] as const).map((n) => (
                  <option key={n} value={n}>
                    {n} spaces
                  </option>
                ))}
              </select>
            </Row>

            {/* Line numbers */}
            <Row label="Line numbers">
              <select
                value={settings.lineNumbers}
                onChange={(e) =>
                  onChange({
                    lineNumbers: e.target
                      .value as EditorSettings['lineNumbers'],
                  })
                }
                className="settings-select"
              >
                <option value="on">On</option>
                <option value="relative">Relative</option>
                <option value="off">Off</option>
              </select>
            </Row>

            {/* Word wrap */}
            <Row label="Word wrap">
              <Toggle
                checked={settings.wordWrap}
                onChange={(v) => onChange({ wordWrap: v })}
              />
            </Row>

            {/* Minimap */}
            <Row label="Minimap">
              <Toggle
                checked={settings.minimap}
                onChange={(v) => onChange({ minimap: v })}
              />
            </Row>
          </div>
        </div>
      )}
    </div>
  )
}

function Row({
  label,
  children,
}: {
  label: string
  children: React.ReactNode
}) {
  return (
    <div className="flex items-center justify-between gap-2">
      <span className="text-xs text-foreground/80">{label}</span>
      {children}
    </div>
  )
}

function Toggle({
  checked,
  onChange,
}: {
  checked: boolean
  onChange: (v: boolean) => void
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      onClick={() => onChange(!checked)}
      className={cn(
        'relative inline-flex h-4 w-7 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors',
        checked ? 'bg-primary' : 'bg-input',
      )}
    >
      <span
        className={cn(
          'pointer-events-none inline-block h-3 w-3 rounded-full bg-background shadow-lg transition-transform',
          checked ? 'translate-x-3' : 'translate-x-0',
        )}
      />
    </button>
  )
}
