import { describe, expect, it } from 'vitest'
import {
  MAX_IMAGE_BYTES,
  MAX_MESSAGE_LENGTH,
  MAX_TITLE_LENGTH,
  validateBugReport,
} from './bugReport'

function file(type: string, size = 10) {
  return new File([new Uint8Array(size)], 'shot', { type })
}

describe('validateBugReport', () => {
  it('accepts a report with no image', () => {
    expect(validateBugReport('Crash', 'It hangs', null)).toEqual({})
  })

  it('accepts each supported image type', () => {
    for (const type of ['image/png', 'image/jpeg', 'image/gif', 'image/webp']) {
      expect(validateBugReport('t', 'm', file(type))).toEqual({})
    }
  })

  it('requires a non-blank title and message', () => {
    const errors = validateBugReport('   ', '', null)
    expect(errors.title).toBeDefined()
    expect(errors.message).toBeDefined()
  })

  it('rejects an over-long title and message', () => {
    const errors = validateBugReport(
      'a'.repeat(MAX_TITLE_LENGTH + 1),
      'a'.repeat(MAX_MESSAGE_LENGTH + 1),
      null,
    )
    expect(errors.title).toBeDefined()
    expect(errors.message).toBeDefined()
  })

  it('rejects an unsupported image type', () => {
    expect(
      validateBugReport('t', 'm', file('application/pdf')).image,
    ).toBeDefined()
    expect(
      validateBugReport('t', 'm', file('image/svg+xml')).image,
    ).toBeDefined()
  })

  it('rejects an oversize image', () => {
    const big = file('image/png', MAX_IMAGE_BYTES + 1)
    expect(validateBugReport('t', 'm', big).image).toBeDefined()
  })
})
