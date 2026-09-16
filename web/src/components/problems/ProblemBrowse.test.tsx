import { fireEvent, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ComponentProps } from 'react'
import { renderWithRouter } from '@/test-utils'
import type { ListProblemsResponse } from '@/lib/queries/problems'
import { ProblemBrowse } from './ProblemBrowse'

const problems: ListProblemsResponse = {
  data: [
    {
      id: 'problem-1' as ListProblemsResponse['data'][number]['id'],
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

  it('renders readable problem metadata and result pagination', async () => {
    await renderWithRouter(<ProblemBrowse {...defaultProps()} />)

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

  it('falls back to the domain label when a problem has no title yet', async () => {
    const untitledData = {
      ...problems,
      data: [{ ...problems.data[0], title: '' }],
    }
    await renderWithRouter(
      <ProblemBrowse {...defaultProps()} data={untitledData} />,
    )

    expect(
      screen.queryByText('Candidate Ranking Tiebreaker'),
    ).not.toBeInTheDocument()
    expect(screen.getAllByText('HR & recruiting')).toHaveLength(2)
  })

  it('emits filter changes from difficulty chips and the domain select', async () => {
    const props = defaultProps()
    await renderWithRouter(<ProblemBrowse {...props} />)

    fireEvent.click(screen.getByRole('button', { name: 'Medium' }))
    expect(props.onDifficultyChange).toHaveBeenCalledWith('medium')

    fireEvent.change(screen.getByLabelText('Domain'), {
      target: { value: 'healthcare' },
    })
    expect(props.onDomainChange).toHaveBeenCalledWith('healthcare')
  })

  it('disables Previous on the first page and emits next page on Next click', async () => {
    const props = defaultProps()
    await renderWithRouter(<ProblemBrowse {...props} />)

    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    expect(props.onPageChange).toHaveBeenCalledWith(2)
  })

  it('disables Next on the last page and emits previous page on Previous click', async () => {
    const props = defaultProps()
    await renderWithRouter(<ProblemBrowse {...props} search={{ page: 2 }} />)

    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: 'Previous' }))
    expect(props.onPageChange).toHaveBeenCalledWith(1)
  })

  it('shows empty corpus state when there are no problems and no filters', async () => {
    const emptyData = { data: [], total: 0, limit: 20, offset: 0 }
    await renderWithRouter(
      <ProblemBrowse {...defaultProps()} data={emptyData} />,
    )

    expect(
      screen.getByRole('heading', { name: 'No problems yet' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Clear filters' }),
    ).not.toBeInTheDocument()
  })

  it('shows filtered empty state and calls onClearFilters when filters are active', async () => {
    const emptyData = { data: [], total: 0, limit: 20, offset: 0 }
    const props = defaultProps()
    await renderWithRouter(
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
    const { unmount } = await renderWithRouter(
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

  it('keeps results visible while updating and exposes refresh recovery', async () => {
    const props = defaultProps()
    await renderWithRouter(
      <ProblemBrowse {...props} isUpdating hasRefreshError />,
    )

    expect(screen.getByText('Candidate Ranking Tiebreaker')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Updating')
    expect(screen.getByRole('alert')).toHaveTextContent(
      'previous results are still shown',
    )
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(props.onRetry).toHaveBeenCalledOnce()
  })
})
