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

function loadSettings(): EditorSettings {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return DEFAULT_SETTINGS
    return { ...DEFAULT_SETTINGS, ...(JSON.parse(raw) as Partial<EditorSettings>) }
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
