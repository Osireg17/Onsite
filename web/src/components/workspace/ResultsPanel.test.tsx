import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect } from 'vitest'
import { ResultsPanel } from './ResultsPanel'
import type { SubmissionResult } from '@/lib/types'

function makeResult(
  overrides: Partial<SubmissionResult> = {},
): SubmissionResult {
  return {
    id: '00000000-0000-0000-0000-000000000001' as SubmissionResult['id'],
    problem_id:
      '00000000-0000-0000-0000-000000000002' as SubmissionResult['problem_id'],
    status: 'completed',
    status_description: '',
    passed: true,
    cases: [],
    created_at: '2026-09-14T00:00:00Z',
    ...overrides,
  }
}

describe('ResultsPanel', () => {
  it('shows empty state when result is null and not submitting', () => {
    render(<ResultsPanel result={null} isSubmitting={false} />)
    expect(screen.getByText(/run your code/i)).toBeInTheDocument()
  })

  it('shows running state while submitting', () => {
    render(<ResultsPanel result={null} isSubmitting={true} />)
    expect(screen.getByText(/running tests/i)).toBeInTheDocument()
  })

  it('shows all-pass banner when every test passes', () => {
    const result = makeResult({
      passed: true,
      cases: [
        { test_id: 't1', path: 'test.py', name: 'test_foo', passed: true },
        { test_id: 't2', path: 'test.py', name: 'test_bar', passed: true },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)
    expect(screen.getByText(/all 2 tests passed/i)).toBeInTheDocument()
  })

  it('shows partial-pass banner when some tests fail', () => {
    const result = makeResult({
      passed: false,
      cases: [
        { test_id: 't1', path: 'test.py', name: 'test_foo', passed: true },
        { test_id: 't2', path: 'test.py', name: 'test_bar', passed: false },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)
    expect(screen.getByText(/1 \/ 2 tests passed/i)).toBeInTheDocument()
  })

  it('renders a row per test case', () => {
    const result = makeResult({
      passed: false,
      cases: [
        { test_id: 't1', path: 'test.py', name: 'test_alpha', passed: true },
        { test_id: 't2', path: 'test.py', name: 'test_beta', passed: false },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)
    expect(screen.getByText('test_alpha')).toBeInTheDocument()
    expect(screen.getByText('test_beta')).toBeInTheDocument()
  })

  it('expands traceback when a failing row is clicked', () => {
    const message = 'AssertionError: expected 2 got 3'
    const result = makeResult({
      passed: false,
      cases: [
        {
          test_id: 't1',
          path: 'test.py',
          name: 'test_bad',
          passed: false,
          message,
        },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)
    expect(screen.queryByText(message)).not.toBeInTheDocument()
    fireEvent.click(screen.getByText('test_bad'))
    expect(screen.getByText(message)).toBeInTheDocument()
  })

  it('renders a case with no traceback as a static row, not a trigger', () => {
    const result = makeResult({
      passed: true,
      cases: [
        { test_id: 't1', path: 'test.py', name: 'test_ok', passed: true },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)

    expect(screen.getByText('test_ok')).toBeInTheDocument()
    // Nothing to reveal, so there is no accordion trigger to click at all.
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })

  it('renders a case with a traceback as a collapsed trigger', () => {
    const result = makeResult({
      passed: false,
      cases: [
        {
          test_id: 't1',
          path: 'test.py',
          name: 'test_bad',
          passed: false,
          message: 'boom',
        },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)

    expect(screen.getByRole('button', { name: /test_bad/ })).toHaveAttribute(
      'aria-expanded',
      'false',
    )
  })

  it('exposes the scrolling viewport, not the wrapper, as the results list', () => {
    const result = makeResult({
      passed: false,
      cases: [
        { test_id: 't1', path: 'test.py', name: 'test_one', passed: false },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)

    // The workspace e2e spec asserts scrollHeight > clientHeight on this
    // element to prove the list scrolls inside the capped drawer. ScrollArea's
    // Root only positions, so the testid has to sit on the viewport or the
    // assertion silently compares a non-scrolling box against itself.
    expect(screen.getByTestId('results-list')).toHaveAttribute(
      'data-slot',
      'scroll-area-viewport',
    )
  })

  it('keeps two tracebacks open at once', () => {
    const result = makeResult({
      passed: false,
      cases: [
        {
          test_id: 't1',
          path: 'test.py',
          name: 'test_one',
          passed: false,
          message: 'first failure',
        },
        {
          test_id: 't2',
          path: 'test.py',
          name: 'test_two',
          passed: false,
          message: 'second failure',
        },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)

    fireEvent.click(screen.getByText('test_one'))
    fireEvent.click(screen.getByText('test_two'))

    // `multiple` — opening the second must not close the first, so a
    // candidate can compare failures side by side.
    expect(screen.getByText('first failure')).toBeInTheDocument()
    expect(screen.getByText('second failure')).toBeInTheDocument()
  })
})
