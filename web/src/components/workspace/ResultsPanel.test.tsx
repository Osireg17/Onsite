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

  it('does not show expand arrow for passing tests', () => {
    const result = makeResult({
      passed: true,
      cases: [
        { test_id: 't1', path: 'test.py', name: 'test_ok', passed: true },
      ],
    })
    render(<ResultsPanel result={result} isSubmitting={false} />)
    // No expand chevron — button is disabled, no ▼ rendered
    expect(screen.queryByText('▼')).not.toBeInTheDocument()
  })
})
