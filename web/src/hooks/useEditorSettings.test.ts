import { describe, it, expect } from 'vitest'
import { sanitise, DEFAULT_SETTINGS } from './useEditorSettings'

describe('sanitise', () => {
  it('accepts a fully valid object', () => {
    const input = {
      fontSize: 16,
      tabSize: 2,
      wordWrap: true,
      minimap: true,
      lineNumbers: 'relative',
    }
    expect(sanitise(input)).toEqual(input)
  })

  it('fills missing fields with defaults (partial storage)', () => {
    const result = sanitise({ fontSize: 18 })
    expect(result.fontSize).toBe(18)
    expect(result.tabSize).toBe(DEFAULT_SETTINGS.tabSize)
    expect(result.lineNumbers).toBe(DEFAULT_SETTINGS.lineNumbers)
  })

  it('rejects fontSize that is a string', () => {
    expect(sanitise({ fontSize: 'large' }).fontSize).toBe(
      DEFAULT_SETTINGS.fontSize,
    )
  })

  it('rejects fontSize below minimum (8)', () => {
    expect(sanitise({ fontSize: 5 }).fontSize).toBe(DEFAULT_SETTINGS.fontSize)
  })

  it('rejects fontSize above maximum (32)', () => {
    expect(sanitise({ fontSize: 99 }).fontSize).toBe(DEFAULT_SETTINGS.fontSize)
  })

  it('rejects tabSize not in [2, 4, 8]', () => {
    expect(sanitise({ tabSize: 3 }).tabSize).toBe(DEFAULT_SETTINGS.tabSize)
  })

  it('rejects tabSize that is a string', () => {
    expect(sanitise({ tabSize: 'four' }).tabSize).toBe(DEFAULT_SETTINGS.tabSize)
  })

  it('rejects invalid lineNumbers string', () => {
    expect(sanitise({ lineNumbers: 'invalid' }).lineNumbers).toBe(
      DEFAULT_SETTINGS.lineNumbers,
    )
  })

  it('rejects non-boolean wordWrap', () => {
    expect(sanitise({ wordWrap: 'yes' }).wordWrap).toBe(
      DEFAULT_SETTINGS.wordWrap,
    )
  })

  it('rejects non-boolean minimap', () => {
    expect(sanitise({ minimap: 1 }).minimap).toBe(DEFAULT_SETTINGS.minimap)
  })

  it('accepts empty object and returns all defaults', () => {
    expect(sanitise({})).toEqual(DEFAULT_SETTINGS)
  })
})
