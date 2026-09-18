import {
  differenceInCalendarDays,
  differenceInHours,
  differenceInSeconds,
  format,
  formatDistanceStrict,
  isValid,
  parseISO,
} from 'date-fns'

/**
 * A short, human timestamp for one attempt in the submission history.
 *
 * `now` is a parameter rather than read inside so callers — tests especially —
 * can pin the reference point without faking timers. This is also why the
 * date-fns `*ToNow` / `isYesterday` helpers are avoided: they read the real
 * system clock and take no base date.
 *
 * Past yesterday it switches to an absolute date. "6 days ago" is hard to
 * place, and this list exists to answer "am I improving over time", which
 * needs real dates once you are beyond the last day or two.
 */
export function formatRelativeTime(iso: string, now: Date): string {
  const then = parseISO(iso)
  if (!isValid(then)) {
    return ''
  }

  // Clock skew between server and client can date an attempt in the future.
  // "just now" is closer to the truth than "in 2 minutes", and this branch
  // catches the negative case because the difference goes below 60 too.
  if (differenceInSeconds(now, then) < 60) {
    return 'just now'
  }

  if (differenceInHours(now, then) < 24) {
    return formatDistanceStrict(then, now, { addSuffix: true })
  }

  // Calendar days, not a 24-48h window: an attempt at 08:00 yesterday is
  // "yesterday" to the candidate even though it is 28 hours ago.
  if (differenceInCalendarDays(now, then) === 1) {
    return 'yesterday'
  }

  const sameYear = then.getFullYear() === now.getFullYear()
  return format(then, sameYear ? 'd MMM' : 'd MMM yyyy')
}

/** The full local timestamp, used as the row's `title` tooltip. */
export function formatAbsoluteTime(iso: string): string {
  const date = parseISO(iso)
  return isValid(date) ? format(date, 'd MMM yyyy, HH:mm') : ''
}
