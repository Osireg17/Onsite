import { fireEvent, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { renderWithRouter } from '@/test-utils'
import { EmptyState } from './EmptyState'
import { ErrorState } from './ErrorState'
import { NotFoundState } from './NotFoundState'

describe('app states', () => {
  it('renders contextual empty-state content without requiring an action', async () => {
    await renderWithRouter(
      <EmptyState
        title="No results"
        description="Try changing your filters."
      />,
    )

    expect(
      screen.getByRole('heading', { name: 'No results' }),
    ).toBeInTheDocument()
    expect(screen.getByText('Try changing your filters.')).toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })

  it('renders an optional empty-state action', async () => {
    await renderWithRouter(
      <EmptyState
        title="No results"
        description="Try changing your filters."
        action={<button type="button">Clear filters</button>}
      />,
    )

    expect(
      screen.getByRole('button', { name: 'Clear filters' }),
    ).toBeInTheDocument()
  })

  it('retries errors without exposing exception details', async () => {
    const onRetry = vi.fn()
    await renderWithRouter(<ErrorState onRetry={onRetry} />)

    expect(
      screen.getByRole('heading', { name: 'Something went wrong' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByText('database password leaked'),
    ).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go home' })).toHaveAttribute(
      'href',
      '/',
    )

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(onRetry).toHaveBeenCalledOnce()
  })

  it('renders a branded 404 with a route home', async () => {
    await renderWithRouter(<NotFoundState />)

    expect(screen.getByText('404')).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'Page not found' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go home' })).toHaveAttribute(
      'href',
      '/',
    )
  })
})
