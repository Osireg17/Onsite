export const MAX_TITLE_LENGTH = 120
export const MAX_MESSAGE_LENGTH = 5000
export const MAX_IMAGE_BYTES = 5 << 20
export const IMAGE_TYPES = [
  'image/png',
  'image/jpeg',
  'image/gif',
  'image/webp',
]

export type BugReportErrors = {
  title?: string
  message?: string
  image?: string
}

export function validateBugReport(
  title: string,
  message: string,
  image: File | null,
): BugReportErrors {
  const errors: BugReportErrors = {}
  if (!title.trim()) errors.title = 'Add a short title.'
  else if (title.trim().length > MAX_TITLE_LENGTH)
    errors.title = `Keep the title under ${MAX_TITLE_LENGTH} characters.`
  if (!message.trim()) errors.message = 'Describe what went wrong.'
  else if (message.trim().length > MAX_MESSAGE_LENGTH)
    errors.message = `Keep the description under ${MAX_MESSAGE_LENGTH} characters.`
  if (image && !IMAGE_TYPES.includes(image.type))
    errors.image = 'Use a PNG, JPEG, GIF or WebP image.'
  else if (image && image.size > MAX_IMAGE_BYTES)
    errors.image = 'The image must be 5 MB or smaller.'
  return errors
}
