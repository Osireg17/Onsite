import { describe, expect, it } from 'vitest'
import { formatAbsoluteTime, formatRelativeTime } from './time'

// Midday UTC so the local-timezone calendar-day boundary isn't adjacent to any
// case below, whatever timezone the suite runs in.
const now = new Date('2026-09-18T12:00:00Z')

function ago(seconds: number): string {
  return new Date(now.getTime() - seconds * 1000).toISOString()
}

const MINUTE = 60
const HOUR = 60 * MINUTE

describe('formatRelativeTime', () => {
  it('calls anything under a minute "just now"', () => {
    expect(formatRelativeTime(ago(0), now)).toBe('just now')
    expect(formatRelativeTime(ago(59), now)).toBe('just now')
  })

  it('treats a future timestamp as just now rather than negative', () => {
    // Server/client clock skew can date an attempt slightly ahead. date-fns
    // would otherwise render this as "in 2 minutes".
    expect(formatRelativeTime(ago(-120), now)).toBe('just now')
  })

  it('reports minutes and hours within the last day', () => {
    expect(formatRelativeTime(ago(MINUTE), now)).toBe('1 minute ago')
    expect(formatRelativeTime(ago(5 * MINUTE), now)).toBe('5 minutes ago')
    expect(formatRelativeTime(ago(3 * HOUR), now)).toBe('3 hours ago')
    expect(formatRelativeTime(ago(23 * HOUR), now)).toBe('23 hours ago')
  })

  it('never says "about" — strict distances only', () => {
    // formatDistance (non-strict) renders 59 minutes as "about 1 hour ago",
    // which misreports the attempt the candidate just made.
    expect(formatRelativeTime(ago(59 * MINUTE), now)).toBe('59 minutes ago')
    expect(formatRelativeTime(ago(90 * MINUTE), now)).not.toMatch(/about/)
  })

  it('says yesterday by calendar day, not by a 24-hour window', () => {
    // 28h ago is still "yesterday" to the candidate.
    expect(formatRelativeTime(ago(28 * HOUR), now)).toBe('yesterday')
  })

  it('falls back to an absolute date beyond yesterday', () => {
    const result = formatRelativeTime(ago(5 * 24 * HOUR), now)
    expect(result).not.toMatch(/ago|yesterday/)
    expect(result).toBe('13 Sep')
  })

  it('includes the year once the attempt is from a different one', () => {
    expect(formatRelativeTime('2024-03-02T12:00:00Z', now)).toBe('2 Mar 2024')
  })

  it('returns an empty string for an unparseable timestamp', () => {
    expect(formatRelativeTime('not a date', now)).toBe('')
  })
})

describe('formatAbsoluteTime', () => {
  it('renders a full timestamp for the row tooltip', () => {
    expect(formatAbsoluteTime('2026-09-18T12:00:00Z')).toMatch(
      /18 Sep 2026, \d{2}:\d{2}/,
    )
  })

  it('returns an empty string for an unparseable timestamp', () => {
    expect(formatAbsoluteTime('nope')).toBe('')
  })
})
