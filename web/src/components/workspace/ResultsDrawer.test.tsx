import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect, vi } from 'vitest'
import { ResultsDrawer } from './ResultsDrawer'
import type { SubmissionResult, TestCaseResult } from '@/lib/types'

function makeCase(overrides: Partial<TestCaseResult> = {}): TestCaseResult {
  return {
    test_id: 'tests/test_x.py::test_one',
    path: 'tests/test_x.py',
    name: 'test_one',
    passed: true,
    ...overrides,
  }
}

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
    cases: [makeCase()],
    created_at: '2026-09-14T00:00:00Z',
    ...overrides,
  }
}

describe('ResultsDrawer', () => {
  it('renders the header bar before any run so the panel is discoverable', () => {
    render(
      <ResultsDrawer
        result={null}
        isSubmitting={false}
        open={false}
        onToggle={vi.fn()}
      />,
    )

    expect(
      screen.getByRole('button', { name: /test results/i }),
    ).toBeInTheDocument()
  })

  it('keeps the body out of the DOM while collapsed', () => {
    render(
      <ResultsDrawer
        result={makeResult()}
        isSubmitting={false}
        open={false}
        onToggle={vi.fn()}
      />,
    )

    expect(screen.queryByText('test_one')).not.toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: /test results/i }),
    ).toHaveAttribute('aria-expanded', 'false')
  })

  it('renders the results body when open', () => {
    render(
      <ResultsDrawer
        result={makeResult()}
        isSubmitting={false}
        open={true}
        onToggle={vi.fn()}
      />,
    )

    expect(screen.getByText('test_one')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: /test results/i }),
    ).toHaveAttribute('aria-expanded', 'true')
  })

  it('shows the empty state when opened before a run', () => {
    render(
      <ResultsDrawer
        result={null}
        isSubmitting={false}
        open={true}
        onToggle={vi.fn()}
      />,
    )

    expect(screen.getByText(/run your code/i)).toBeInTheDocument()
  })

  it('calls onToggle when the header bar is clicked', () => {
    const onToggle = vi.fn()
    render(
      <ResultsDrawer
        result={null}
        isSubmitting={false}
        open={false}
        onToggle={onToggle}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: /test results/i }))
    expect(onToggle).toHaveBeenCalledTimes(1)
  })
})
