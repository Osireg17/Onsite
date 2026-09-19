import { createContext, useContext, useEffect, useState } from 'react'
import type { ReactNode } from 'react'

export type Theme = 'light' | 'dark'

export const THEME_STORAGE_KEY = 'onsite-theme'

interface ThemeContextValue {
  theme: Theme
  toggleTheme: () => void
  setTheme: (theme: Theme) => void
}

const ThemeContext = createContext<ThemeContextValue | null>(null)

// The stored preference is only ever a bare 'light' | 'dark' string.
export function isTheme(value: unknown): value is Theme {
  return value === 'light' || value === 'dark'
}

// The OS preference, used when the visitor has made no explicit choice yet.
// Defaults to light where matchMedia is unavailable (old engines, jsdom).
export function systemTheme(): Theme {
  if (typeof window === 'undefined' || !window.matchMedia) return 'light'
  return window.matchMedia('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light'
}

// An explicit stored choice wins; otherwise follow the OS. Storage access is
// guarded so a blocked localStorage (private mode) can never throw here. This
// mirrors the inline script in index.html — keep the two in sync so the class
// applied before paint matches React's initial state (no flash, no correction).
export function resolveInitialTheme(): Theme {
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY)
    if (isTheme(stored)) return stored
  } catch {
    // localStorage unavailable — fall through to the OS preference.
  }
  return systemTheme()
}

function applyThemeClass(theme: Theme) {
  document.documentElement.classList.toggle('dark', theme === 'dark')
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(resolveInitialTheme)

  // Keep the class in sync with state. Persistence is deliberately NOT done
  // here: writing on mount would pin the OS-derived value on the first visit,
  // so a no-choice visitor would stop following their OS. Only an explicit
  // toggle/set persists (below).
  useEffect(() => {
    applyThemeClass(theme)
  }, [theme])

  const persist = (next: Theme) => {
    try {
      localStorage.setItem(THEME_STORAGE_KEY, next)
    } catch {
      // Blocked storage — the in-memory theme still drives the class this session.
    }
    setThemeState(next)
  }

  const setTheme = (next: Theme) => persist(next)
  const toggleTheme = () => persist(theme === 'dark' ? 'light' : 'dark')

  return (
    <ThemeContext.Provider value={{ theme, toggleTheme, setTheme }}>
      {children}
    </ThemeContext.Provider>
  )
}

export function useTheme() {
  const context = useContext(ThemeContext)
  if (!context) {
    throw new Error('useTheme must be used within a ThemeProvider')
  }
  return context
}
