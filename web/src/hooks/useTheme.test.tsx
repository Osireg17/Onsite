import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import {
  isTheme,
  resolveInitialTheme,
  systemTheme,
  ThemeProvider,
  THEME_STORAGE_KEY,
  useTheme,
} from './useTheme'

describe('isTheme', () => {
  it('accepts "light" and "dark"', () => {
    expect(isTheme('light')).toBe(true)
    expect(isTheme('dark')).toBe(true)
  })

  it('rejects anything else', () => {
    expect(isTheme('system')).toBe(false)
    expect(isTheme(null)).toBe(false)
    expect(isTheme(undefined)).toBe(false)
    expect(isTheme(1)).toBe(false)
  })
})

describe('systemTheme', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('returns dark when the OS prefers dark', () => {
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: query.includes('dark'),
      media: query,
      addEventListener() {},
      removeEventListener() {},
    }))
    expect(systemTheme()).toBe('dark')
  })

  it('defaults to light when matchMedia is unavailable (jsdom default)', () => {
    expect(systemTheme()).toBe('light')
  })
})

describe('resolveInitialTheme', () => {
  afterEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('uses an explicit stored choice over the OS', () => {
    localStorage.setItem(THEME_STORAGE_KEY, 'dark')
    expect(resolveInitialTheme()).toBe('dark')
    localStorage.setItem(THEME_STORAGE_KEY, 'light')
    expect(resolveInitialTheme()).toBe('light')
  })

  it('falls back to the OS when nothing is stored', () => {
    expect(resolveInitialTheme()).toBe(systemTheme())
  })

  it('falls back to the OS when the stored value is garbage', () => {
    localStorage.setItem(THEME_STORAGE_KEY, 'purple')
    expect(resolveInitialTheme()).toBe(systemTheme())
  })

  it('does not throw when localStorage is blocked', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    expect(() => resolveInitialTheme()).not.toThrow()
    expect(resolveInitialTheme()).toBe(systemTheme())
  })
})

describe('ThemeProvider / useTheme', () => {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ThemeProvider>{children}</ThemeProvider>
  )

  afterEach(() => {
    localStorage.clear()
    document.documentElement.classList.remove('dark')
    vi.restoreAllMocks()
  })

  it('throws when used outside a provider', () => {
    expect(() => renderHook(() => useTheme())).toThrow(/within a ThemeProvider/)
  })

  it('applies the .dark class when the resolved theme is dark', () => {
    localStorage.setItem(THEME_STORAGE_KEY, 'dark')
    renderHook(() => useTheme(), { wrapper })
    expect(document.documentElement.classList.contains('dark')).toBe(true)
  })

  it('toggle flips the theme, the class, and persists the choice', () => {
    const { result } = renderHook(() => useTheme(), { wrapper })
    expect(result.current.theme).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    act(() => result.current.toggleTheme())

    expect(result.current.theme).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')
  })

  it('does not persist the OS-derived theme until an explicit choice', () => {
    renderHook(() => useTheme(), { wrapper })
    // No toggle → nothing pinned, so a later visit still follows the OS.
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBeNull()
  })
})
