import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ComponentProps } from 'react'
import { renderWithRouter } from '@/test-utils'
import { ProblemBrowse } from './ProblemBrowse'

const problems = {
  data: [
    {
      id: 'problem-1',
      domain: 'hr-recruiting',
      task_types: 'bug-fix+feature-extension',
      difficulty: 'hard',
      title: 'Candidate Ranking Tiebreaker',
      created_at: '2026-09-12T12:00:00Z',
    },
  ],
  total: 21,
  limit: 20,
  offset: 0,
}

function defaultProps(): ComponentProps<typeof ProblemBrowse> {
  return {
    search: {},
    data: problems,
    isInitialLoading: false,
    isUpdating: false,
    hasRefreshError: false,
    onDifficultyChange: vi.fn(),
    onDomainChange: vi.fn(),
    onPageChange: vi.fn(),
    onClearFilters: vi.fn(),
    onRetry: vi.fn(),
  }
}

describe('ProblemBrowse', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('renders readable problem metadata and result pagination', () => {
    render(<ProblemBrowse {...defaultProps()} />)

    expect(
      screen.getByRole('heading', { name: 'Problem library' }),
    ).toBeInTheDocument()
    expect(screen.getByText('21 problems')).toBeInTheDocument()
    expect(screen.getByText('Candidate Ranking Tiebreaker')).toBeInTheDocument()
    expect(screen.getAllByText('HR & recruiting')).toHaveLength(2)
    expect(screen.getByText('hard')).toBeInTheDocument()
    expect(screen.getByText('Bug fix')).toBeInTheDocument()
    expect(screen.getByText('Feature extension')).toBeInTheDocument()
    expect(screen.getByText('Page 1 of 2')).toBeInTheDocument()
  })

  it('falls back to the domain label when a problem has no title yet', () => {
    const untitledData = {
      ...problems,
      data: [{ ...problems.data[0], title: '' }],
    }
    render(<ProblemBrowse {...defaultProps()} data={untitledData} />)

    expect(
      screen.queryByText('Candidate Ranking Tiebreaker'),
    ).not.toBeInTheDocument()
    expect(screen.getAllByText('HR & recruiting')).toHaveLength(2)
  })

  it('emits filter changes from difficulty chips and the domain select', () => {
    const props = defaultProps()
    render(<ProblemBrowse {...props} />)

    fireEvent.click(screen.getByRole('button', { name: 'Medium' }))
    expect(props.onDifficultyChange).toHaveBeenCalledWith('medium')

    fireEvent.change(screen.getByLabelText('Domain'), {
      target: { value: 'healthcare' },
    })
    expect(props.onDomainChange).toHaveBeenCalledWith('healthcare')
  })

  it('moves between pages and disables controls at the bounds', () => {
    const props = defaultProps()
    const { rerender } = render(<ProblemBrowse {...props} />)

    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    expect(props.onPageChange).toHaveBeenCalledWith(2)

    rerender(<ProblemBrowse {...props} search={{ page: 2 }} />)
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Previous' }))
    expect(props.onPageChange).toHaveBeenCalledWith(1)
  })

  it('distinguishes an empty corpus from filtered zero matches', () => {
    const emptyData = { data: [], total: 0, limit: 20, offset: 0 }
    const props = defaultProps()
    const { rerender } = render(<ProblemBrowse {...props} data={emptyData} />)

    expect(
      screen.getByRole('heading', { name: 'No problems yet' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Clear filters' }),
    ).not.toBeInTheDocument()

    rerender(
      <ProblemBrowse
        {...props}
        data={emptyData}
        search={{ difficulty: 'easy' }}
      />,
    )
    expect(
      screen.getByRole('heading', { name: 'No matching problems' }),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    expect(props.onClearFilters).toHaveBeenCalledOnce()
  })

  it('shows initial loading and full error states when no data is available', async () => {
    const props = defaultProps()
    const { unmount } = render(
      <ProblemBrowse {...props} data={undefined} isInitialLoading />,
    )

    expect(screen.getByRole('status')).toHaveTextContent('Loading problems')
    unmount()

    await renderWithRouter(
      <ProblemBrowse {...props} data={undefined} isInitialLoading={false} />,
    )
    expect(
      screen.getByRole('heading', { name: 'Something went wrong' }),
    ).toBeInTheDocument()
  })

  it('keeps results visible while updating and exposes refresh recovery', () => {
    const props = defaultProps()
    render(<ProblemBrowse {...props} isUpdating hasRefreshError />)

    expect(screen.getByText('Candidate Ranking Tiebreaker')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Updating')
    expect(screen.getByRole('alert')).toHaveTextContent(
      'previous results are still shown',
    )
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(props.onRetry).toHaveBeenCalledOnce()
  })
})
