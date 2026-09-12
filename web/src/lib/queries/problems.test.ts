import { describe, expect, it } from 'vitest'
import { buildProblemsPath, PROBLEMS_PAGE_SIZE } from './problems'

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
