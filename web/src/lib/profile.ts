import {
  isClerkAPIResponseError,
  isReverificationCancelledError,
} from '@clerk/react/errors'

export function formatMemberSince(date: Date): string {
  return new Intl.DateTimeFormat('en-GB', {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(date)
}

export function getClerkErrorMessage(error: unknown): string {
  if (isReverificationCancelledError(error)) {
    return 'Verification was cancelled. No changes were made.'
  }

  if (isClerkAPIResponseError(error)) {
    const firstError = error.errors[0]
    return (
      firstError?.longMessage ??
      firstError?.message ??
      'Clerk could not complete this request.'
    )
  }

  if (error instanceof Error && error.message) {
    return error.message
  }

  return 'Something went wrong. Please try again.'
}
