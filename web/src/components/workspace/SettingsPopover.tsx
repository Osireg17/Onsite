import { Settings } from 'lucide-react'
import type { EditorSettings } from '@/hooks/useEditorSettings'
import { Button } from '@/components/ui/button'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'

interface SettingsPopoverProps {
  settings: EditorSettings
  onChange: (patch: Partial<EditorSettings>) => void
}

const FONT_SIZES = [12, 13, 14, 15, 16, 18] as const
const TAB_SIZES = [2, 4, 8] as const
const LINE_NUMBER_OPTIONS: ReadonlyArray<{
  value: EditorSettings['lineNumbers']
  label: string
}> = [
  { value: 'on', label: 'On' },
  { value: 'relative', label: 'Relative' },
  { value: 'off', label: 'Off' },
]

export function SettingsPopover({ settings, onChange }: SettingsPopoverProps) {
  return (
    <Popover>
      <PopoverTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon"
            title="Editor settings"
            className="size-9 shrink-0 rounded-none text-muted-foreground"
          >
            <Settings />
          </Button>
        }
      />

      <PopoverContent align="end" className="w-56">
        <p className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
          Editor settings
        </p>

        <FieldGroup className="gap-3">
          <Field orientation="horizontal">
            <FieldLabel htmlFor="editor-font-size" className="text-xs">
              Font size
            </FieldLabel>
            <NativeSelect
              size="sm"
              id="editor-font-size"
              value={settings.fontSize}
              onChange={(e) => onChange({ fontSize: Number(e.target.value) })}
            >
              {FONT_SIZES.map((n) => (
                <NativeSelectOption key={n} value={n}>
                  {n}px
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Field>

          <Field orientation="horizontal">
            <FieldLabel htmlFor="editor-tab-size" className="text-xs">
              Tab size
            </FieldLabel>
            <NativeSelect
              size="sm"
              id="editor-tab-size"
              value={settings.tabSize}
              onChange={(e) =>
                onChange({
                  tabSize: Number(e.target.value) as EditorSettings['tabSize'],
                })
              }
            >
              {TAB_SIZES.map((n) => (
                <NativeSelectOption key={n} value={n}>
                  {n} spaces
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Field>

          <Field orientation="horizontal">
            <FieldLabel htmlFor="editor-line-numbers" className="text-xs">
              Line numbers
            </FieldLabel>
            <NativeSelect
              size="sm"
              id="editor-line-numbers"
              value={settings.lineNumbers}
              onChange={(e) =>
                onChange({
                  lineNumbers: e.target.value as EditorSettings['lineNumbers'],
                })
              }
            >
              {LINE_NUMBER_OPTIONS.map((option) => (
                <NativeSelectOption key={option.value} value={option.value}>
                  {option.label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Field>

          <Field orientation="horizontal">
            <FieldLabel htmlFor="editor-word-wrap" className="text-xs">
              Word wrap
            </FieldLabel>
            <Switch
              id="editor-word-wrap"
              size="sm"
              checked={settings.wordWrap}
              onCheckedChange={(checked) => onChange({ wordWrap: checked })}
            />
          </Field>

          <Field orientation="horizontal">
            <FieldLabel htmlFor="editor-minimap" className="text-xs">
              Minimap
            </FieldLabel>
            <Switch
              id="editor-minimap"
              size="sm"
              checked={settings.minimap}
              onCheckedChange={(checked) => onChange({ minimap: checked })}
            />
          </Field>
        </FieldGroup>
      </PopoverContent>
    </Popover>
  )
}
