import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect, vi } from 'vitest'
import { SettingsPopover } from './SettingsPopover'
import { DEFAULT_SETTINGS } from '@/hooks/useEditorSettings'
import type { EditorSettings } from '@/hooks/useEditorSettings'

function renderPopover(settings: Partial<EditorSettings> = {}) {
  const onChange = vi.fn()
  render(
    <SettingsPopover
      settings={{ ...DEFAULT_SETTINGS, ...settings }}
      onChange={onChange}
    />,
  )
  return { onChange }
}

function open() {
  fireEvent.click(screen.getByTitle('Editor settings'))
}

describe('SettingsPopover', () => {
  it('keeps the panel closed until the trigger is used', () => {
    renderPopover()
    expect(screen.queryByLabelText('Font size')).not.toBeInTheDocument()
  })

  it('associates every control with its label', () => {
    renderPopover()
    open()

    // These resolve by accessible name, which only works because the labels
    // are real <label for> elements rather than plain spans.
    expect(screen.getByLabelText('Font size')).toBeInTheDocument()
    expect(screen.getByLabelText('Tab size')).toBeInTheDocument()
    expect(screen.getByLabelText('Line numbers')).toBeInTheDocument()
    // Switch renders a role="switch" button alongside a hidden input, so
    // both match the label — query the one that carries the semantics.
    expect(
      screen.getByRole('switch', { name: 'Word wrap' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('switch', { name: 'Minimap' })).toBeInTheDocument()
  })

  it('renders one select per dropdown setting, not a nested select', () => {
    renderPopover()
    open()

    const fontSize = screen.getByLabelText('Font size')
    expect(fontSize.tagName).toBe('SELECT')
    expect(fontSize.querySelector('select')).toBeNull()
  })

  it('reflects the current settings', () => {
    renderPopover({ fontSize: 18, tabSize: 2, lineNumbers: 'relative' })
    open()

    expect(screen.getByLabelText('Font size')).toHaveValue('18')
    expect(screen.getByLabelText('Tab size')).toHaveValue('2')
    expect(screen.getByLabelText('Line numbers')).toHaveValue('relative')
  })

  it('patches only the changed setting', () => {
    const { onChange } = renderPopover()
    open()

    fireEvent.change(screen.getByLabelText('Font size'), {
      target: { value: '16' },
    })
    expect(onChange).toHaveBeenCalledWith({ fontSize: 16 })
  })

  it('coerces tab size to a number, not the raw string value', () => {
    const { onChange } = renderPopover()
    open()

    fireEvent.change(screen.getByLabelText('Tab size'), {
      target: { value: '8' },
    })
    expect(onChange).toHaveBeenCalledWith({ tabSize: 8 })
  })

  it('exposes the toggles as switches carrying their checked state', () => {
    renderPopover({ wordWrap: true, minimap: false })
    open()

    expect(screen.getByRole('switch', { name: 'Word wrap' })).toBeChecked()
    expect(screen.getByRole('switch', { name: 'Minimap' })).not.toBeChecked()
  })

  it('reports a toggle flip', () => {
    const { onChange } = renderPopover({ minimap: false })
    open()

    fireEvent.click(screen.getByRole('switch', { name: 'Minimap' }))
    expect(onChange).toHaveBeenCalledWith({ minimap: true })
  })
})
