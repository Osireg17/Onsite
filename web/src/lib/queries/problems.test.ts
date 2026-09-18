import { describe, expect, it } from 'vitest'
import {
  buildProblemsPath,
  buildProblemPath,
  buildSubmissionsPath,
  PROBLEMS_PAGE_SIZE,
  SUBMISSIONS_PAGE_SIZE,
} from './problems'
import type { UUID } from '@/lib/types'

describe('buildProblemsPath', () => {
  it('requests the first unfiltered page with the fixed page size', () => {
    expect(buildProblemsPath({ page: 1 })).toBe(
      `/problems?limit=${PROBLEMS_PAGE_SIZE}&offset=0`,
    )
  })

  it('serializes both filters and converts pages to offsets', () => {
    expect(
      buildProblemsPath({
        difficulty: 'medium',
        domain: 'social-media',
        page: 3,
      }),
    ).toBe(
      `/problems?difficulty=medium&domain=social-media&limit=${PROBLEMS_PAGE_SIZE}&offset=40`,
    )
  })
})

const testId = '550e8400-e29b-41d4-a716-446655440000' as UUID

describe('buildProblemPath', () => {
  it('returns the detail path for a given problem id', () => {
    expect(buildProblemPath(testId)).toBe(`/problems/${testId}`)
  })
})

describe('buildSubmissionsPath', () => {
  it('requests the first page with the fixed page size', () => {
    expect(buildSubmissionsPath(testId, 1)).toBe(
      `/problems/${testId}/submissions?limit=${SUBMISSIONS_PAGE_SIZE}&offset=0`,
    )
  })

  it('converts pages to offsets', () => {
    expect(buildSubmissionsPath(testId, 3)).toBe(
      `/problems/${testId}/submissions?limit=${SUBMISSIONS_PAGE_SIZE}&offset=${SUBMISSIONS_PAGE_SIZE * 2}`,
    )
  })

  it('never sends a limit the server would reject', () => {
    // submission_history_handler.go 400s on limit outside 1..100.
    expect(SUBMISSIONS_PAGE_SIZE).toBeGreaterThanOrEqual(1)
    expect(SUBMISSIONS_PAGE_SIZE).toBeLessThanOrEqual(100)
  })
})
