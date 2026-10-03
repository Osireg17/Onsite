import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect, vi } from 'vitest'
import { Sidebar } from './Sidebar'
import type { ProblemFile, UUID } from '@/lib/types'
import type { SubmissionHistoryProps } from './SubmissionHistory'

const history: SubmissionHistoryProps = {
  data: {
    data: [
      {
        id: '00000000-0000-0000-0000-000000000001' as UUID,
        passed: true,
        language: 'python',
        created_at: new Date().toISOString(),
      },
    ],
    total: 1,
    limit: 20,
    offset: 0,
  },
  isInitialLoading: false,
  isUpdating: false,
  hasError: false,
  page: 1,
  onPageChange: vi.fn(),
  onRetry: vi.fn(),
}

const files: ProblemFile[] = [
  { path: 'src/cart.py', content: 'x = 1', role: 'starter' },
  { path: 'tests/test_cart.py', content: 'assert True', role: 'test' },
  { path: 'README.md', content: '# Spec', role: 'spec' },
]

function renderSidebar(overrides: Partial<Parameters<typeof Sidebar>[0]> = {}) {
  const props = {
    view: 'problem' as const,
    onViewChange: vi.fn(),
    problemContent: '# Fix the cart\n\nThe total is wrong.',
    specContent: '# Shopping cart\n\nImplement the total.',
    files,
    activeFile: 'src/cart.py',
    onFileSelect: vi.fn(),
    isCollapsed: false,
    onToggleCollapse: vi.fn(),
    history,
    ...overrides,
  }
  return { props, ...render(<Sidebar {...props} />) }
}

describe('Sidebar', () => {
  it('renders a tab for each view', () => {
    renderSidebar()
    expect(screen.getByRole('tab', { name: 'Problem' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'README' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Files' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'History' })).toBeInTheDocument()
  })

  it('renders the attempt history in the history view', () => {
    renderSidebar({ view: 'history' })
    expect(screen.getByText('Passed')).toBeInTheDocument()
    expect(screen.getByText('1 attempt')).toBeInTheDocument()
  })

  it('marks the active view as selected', () => {
    renderSidebar({ view: 'explorer' })
    expect(screen.getByRole('tab', { name: 'Files' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    expect(screen.getByRole('tab', { name: 'Problem' })).toHaveAttribute(
      'aria-selected',
      'false',
    )
  })

  it('renders the problem statement in the problem view, not the README', () => {
    renderSidebar()
    expect(
      screen.getByRole('heading', { name: 'Fix the cart' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: 'Shopping cart' }),
    ).not.toBeInTheDocument()
  })

  it('renders the spec markdown in the README view', () => {
    renderSidebar({ view: 'readme' })
    expect(
      screen.getByRole('heading', { name: 'Shopping cart' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: 'Fix the cart' }),
    ).not.toBeInTheDocument()
  })

  it('hides the Problem tab for problems that have no statement', () => {
    renderSidebar({ view: 'readme', problemContent: '' })
    expect(
      screen.queryByRole('tab', { name: 'Problem' }),
    ).not.toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'README' })).toBeInTheDocument()
  })

  it('reports the README tab when it is picked', () => {
    const { props } = renderSidebar()
    fireEvent.click(screen.getByRole('tab', { name: 'README' }))
    expect(props.onViewChange).toHaveBeenCalledWith('readme')
  })

  it('renders the file explorer in the explorer view, hiding the spec file', () => {
    renderSidebar({ view: 'explorer' })
    expect(screen.getByText('src')).toBeInTheDocument()
    expect(screen.getByText('cart.py')).toBeInTheDocument()
    expect(screen.getByText('tests')).toBeInTheDocument()
    expect(screen.getByText('test_cart.py')).toBeInTheDocument()
    // spec and source files are never listed for the candidate
    expect(screen.queryByText('README.md')).not.toBeInTheDocument()
  })

  it('selects a file by its full path and collapses folders', () => {
    const { props } = renderSidebar({ view: 'explorer' })
    fireEvent.click(screen.getByText('cart.py'))
    expect(props.onFileSelect).toHaveBeenCalledWith('src/cart.py')
    // basenames collide across folders, so the full path stays reachable
    expect(screen.getByText('cart.py').closest('button')).toHaveAttribute(
      'title',
      'src/cart.py',
    )

    fireEvent.click(screen.getByRole('button', { name: 'src' }))
    expect(screen.queryByText('cart.py')).not.toBeInTheDocument()
    expect(screen.getByText('test_cart.py')).toBeInTheDocument()
  })

  it('reports the view the user picked', () => {
    const { props } = renderSidebar()
    fireEvent.click(screen.getByRole('tab', { name: 'Files' }))
    expect(props.onViewChange).toHaveBeenCalledWith('explorer')
  })

  it('exposes the scrolling viewport, not the wrapper, as the problem pane', () => {
    renderSidebar()
    // The e2e spec sets scrollTop on this element, so it has to be the
    // ScrollArea viewport rather than its positioning Root.
    const pane = screen.getByTestId('problem-pane')
    expect(pane).toHaveAttribute('data-slot', 'scroll-area-viewport')
  })

  it('calls onToggleCollapse from the collapse control', () => {
    const { props } = renderSidebar()
    fireEvent.click(screen.getByTitle('Collapse sidebar'))
    expect(props.onToggleCollapse).toHaveBeenCalled()
  })
})
