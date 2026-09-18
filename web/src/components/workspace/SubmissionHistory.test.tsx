import { render, screen, fireEvent } from '@testing-library/react'
import { describe, it, expect, vi } from 'vitest'
import { SubmissionHistory } from './SubmissionHistory'
import type { SubmissionHistoryProps } from './SubmissionHistory'
import type { HistoryItem, ListSubmissionsResponse, UUID } from '@/lib/types'

function makeItem(
  n: number,
  overrides: Partial<HistoryItem> = {},
): HistoryItem {
  return {
    id: `00000000-0000-0000-0000-00000000000${n}` as UUID,
    passed: false,
    language: 'python',
    created_at: new Date().toISOString(),
    ...overrides,
  }
}

function makePage(
  overrides: Partial<ListSubmissionsResponse> = {},
): ListSubmissionsResponse {
  return {
    data: [makeItem(1)],
    total: 1,
    limit: 20,
    offset: 0,
    ...overrides,
  }
}

function renderHistory(overrides: Partial<SubmissionHistoryProps> = {}) {
  const props: SubmissionHistoryProps = {
    data: makePage(),
    isInitialLoading: false,
    isUpdating: false,
    hasError: false,
    page: 1,
    onPageChange: vi.fn(),
    onRetry: vi.fn(),
    ...overrides,
  }
  render(<SubmissionHistory {...props} />)
  return props
}

const previous = () =>
  screen.getByRole('button', { name: 'Go to previous page' })
const next = () => screen.getByRole('button', { name: 'Go to next page' })

describe('SubmissionHistory', () => {
  it('shows a loading state on first load', () => {
    renderHistory({ data: undefined, isInitialLoading: true })
    expect(screen.getByRole('status')).toHaveTextContent('Loading attempts')
  })

  it('shows loading, not an error, before the enabled query has started', () => {
    // A query that has just flipped from disabled to enabled fetches in an
    // effect, so its first render has no data, no error and isLoading false.
    // That is the frame a candidate sees when they open the History tab.
    renderHistory({
      data: undefined,
      isInitialLoading: false,
      hasError: false,
    })

    expect(screen.getByRole('status')).toHaveTextContent('Loading attempts')
    expect(
      screen.queryByText(/couldn't load your attempts/i),
    ).not.toBeInTheDocument()
  })

  it('distinguishes zero attempts from a failed fetch', () => {
    // The API returns 200 {data: [], total: 0} for a problem the candidate
    // simply hasn't tried — that must not read as an error.
    renderHistory({ data: makePage({ data: [], total: 0 }) })

    expect(screen.getByText('No attempts yet')).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /try again/i }),
    ).not.toBeInTheDocument()
  })

  it('offers a retry when the fetch failed with nothing cached', () => {
    const props = renderHistory({ data: undefined, hasError: true })

    expect(screen.getByText(/couldn't load your attempts/i)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /try again/i }))
    expect(props.onRetry).toHaveBeenCalled()
  })

  it('keeps results on screen when a refresh fails', () => {
    // A failed refetch must not throw away the page the candidate is reading.
    renderHistory({
      data: makePage({ data: [makeItem(1, { passed: true })] }),
      hasError: true,
    })

    expect(screen.getByRole('alert')).toHaveTextContent(/couldn't refresh/i)
    expect(screen.getByText('Passed')).toBeInTheDocument()
  })

  it('reports that a refresh is in flight', () => {
    renderHistory({ isUpdating: true })
    expect(screen.getByText('Updating…')).toBeInTheDocument()
  })

  it('labels pass and fail outcomes distinctly', () => {
    renderHistory({
      data: makePage({
        data: [makeItem(1, { passed: true }), makeItem(2, { passed: false })],
        total: 2,
      }),
    })

    expect(screen.getByText('Passed')).toBeInTheDocument()
    expect(screen.getByText('Failed')).toBeInTheDocument()
  })

  it('shows the language each attempt was made in', () => {
    renderHistory()
    expect(screen.getByText('python')).toBeInTheDocument()
  })

  it('numbers attempts counting down from the total, across pages', () => {
    // Page 2 of 45 attempts starts at #25, so the numbering is continuous
    // rather than restarting per page.
    renderHistory({
      data: makePage({
        data: [makeItem(1), makeItem(2)],
        total: 45,
        offset: 20,
      }),
      page: 2,
    })

    expect(screen.getByText('#25')).toBeInTheDocument()
    expect(screen.getByText('#24')).toBeInTheDocument()
  })

  it('pluralises the attempt count', () => {
    renderHistory({ data: makePage({ total: 1 }) })
    expect(screen.getByText('1 attempt')).toBeInTheDocument()
  })

  it('hides pagination when everything fits on one page', () => {
    renderHistory({ data: makePage({ total: 3, limit: 20 }) })
    expect(
      screen.queryByRole('button', { name: 'Go to next page' }),
    ).not.toBeInTheDocument()
  })

  it('derives the page count from the limit the server echoed back', () => {
    // submission_history_handler.go clamps limit to 1..100, so the count
    // must come from the response and not from the requested page size.
    renderHistory({ data: makePage({ total: 25, limit: 10 }) })
    expect(screen.getByText('Page 1 of 3')).toBeInTheDocument()
  })

  it('disables Previous on the first page and emits the next page', () => {
    const props = renderHistory({
      data: makePage({ total: 45, limit: 20 }),
      page: 1,
    })

    expect(previous()).toBeDisabled()
    fireEvent.click(next())
    expect(props.onPageChange).toHaveBeenCalledWith(2)
  })

  it('disables Next on the last page and emits the previous page', () => {
    const props = renderHistory({
      data: makePage({ total: 45, limit: 20, offset: 40 }),
      page: 3,
    })

    expect(next()).toBeDisabled()
    fireEvent.click(previous())
    expect(props.onPageChange).toHaveBeenCalledWith(2)
  })

  it('disables both controls while a refresh is in flight', () => {
    renderHistory({
      data: makePage({ total: 45, limit: 20 }),
      page: 2,
      isUpdating: true,
    })

    // Paging mid-refresh would race the in-flight request.
    expect(previous()).toBeDisabled()
    expect(next()).toBeDisabled()
  })

  it('exposes the scrolling viewport, not the wrapper, as the list', () => {
    renderHistory()
    expect(screen.getByTestId('history-list')).toHaveAttribute(
      'data-slot',
      'scroll-area-viewport',
    )
  })

  it('gives each row a machine-readable timestamp and a full one on hover', () => {
    renderHistory({
      data: makePage({
        data: [makeItem(1, { created_at: '2026-09-13T12:00:00Z' })],
      }),
    })

    const time = screen.getByText(/13 Sep/)
    expect(time).toHaveAttribute('dateTime', '2026-09-13T12:00:00Z')
    expect(time.getAttribute('title')).toMatch(/13 Sep 2026/)
  })
})
