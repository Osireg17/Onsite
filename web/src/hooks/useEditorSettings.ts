import { useState, useEffect } from 'react'

export interface EditorSettings {
  fontSize: number
  tabSize: 2 | 4 | 8
  wordWrap: boolean
  minimap: boolean
  lineNumbers: 'on' | 'off' | 'relative'
}

const STORAGE_KEY = 'onsite-editor-settings'

export const DEFAULT_SETTINGS: EditorSettings = {
  fontSize: 14,
  tabSize: 4,
  wordWrap: false,
  minimap: false,
  lineNumbers: 'on',
}

const VALID_TAB_SIZES: readonly number[] = [2, 4, 8]
const VALID_LINE_NUMBERS: readonly string[] = ['on', 'off', 'relative']

export function sanitise(raw: Record<string, unknown>): EditorSettings {
  return {
    fontSize:
      typeof raw.fontSize === 'number' &&
      raw.fontSize >= 8 &&
      raw.fontSize <= 32
        ? raw.fontSize
        : DEFAULT_SETTINGS.fontSize,
    tabSize: VALID_TAB_SIZES.includes(raw.tabSize as number)
      ? (raw.tabSize as EditorSettings['tabSize'])
      : DEFAULT_SETTINGS.tabSize,
    wordWrap:
      typeof raw.wordWrap === 'boolean'
        ? raw.wordWrap
        : DEFAULT_SETTINGS.wordWrap,
    minimap:
      typeof raw.minimap === 'boolean' ? raw.minimap : DEFAULT_SETTINGS.minimap,
    lineNumbers: VALID_LINE_NUMBERS.includes(raw.lineNumbers as string)
      ? (raw.lineNumbers as EditorSettings['lineNumbers'])
      : DEFAULT_SETTINGS.lineNumbers,
  }
}

function loadSettings(): EditorSettings {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return DEFAULT_SETTINGS
    const parsed: unknown = JSON.parse(raw)
    if (
      typeof parsed !== 'object' ||
      parsed === null ||
      Array.isArray(parsed)
    ) {
      return DEFAULT_SETTINGS
    }
    return sanitise(parsed as Record<string, unknown>)
  } catch {
    return DEFAULT_SETTINGS
  }
}

export function useEditorSettings() {
  const [settings, setSettings] = useState<EditorSettings>(loadSettings)

  useEffect(() => {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(settings))
  }, [settings])

  return { settings, setSettings }
}
