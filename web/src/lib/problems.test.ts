import { describe, expect, expectTypeOf, it } from 'vitest'
import {
  DIFFICULTIES,
  DOMAINS,
  type Difficulty,
  type Domain,
  getDomainLabel,
  getTaskTypeLabels,
  normalizeProblemsSearch,
} from './problems'

describe('API enum coverage', () => {
  it('lists every difficulty the API accepts', () => {
    expectTypeOf<Difficulty>().toEqualTypeOf<(typeof DIFFICULTIES)[number]>()
    expect(new Set(DIFFICULTIES).size).toBe(DIFFICULTIES.length)
  })

  it('lists every domain the API accepts', () => {
    expectTypeOf<Domain>().toEqualTypeOf<(typeof DOMAINS)[number]['value']>()
    expect(new Set(DOMAINS.map((d) => d.value)).size).toBe(DOMAINS.length)
  })
})

describe('normalizeProblemsSearch', () => {
  it('keeps supported filters and positive pages', () => {
    expect(
      normalizeProblemsSearch({
        difficulty: 'hard',
        domain: 'devtools-saas',
        page: 3,
      }),
    ).toEqual({
      difficulty: 'hard',
      domain: 'devtools-saas',
      page: 3,
    })
  })

  it('accepts a page parsed from a shared URL', () => {
    expect(normalizeProblemsSearch({ page: '4' })).toEqual({ page: 4 })
  })

  it.each([
    { difficulty: 'extreme', domain: 'unknown', page: -1 },
    { difficulty: 4, domain: null, page: 'abc' },
    { page: 1 },
    { page: 2.5 },
  ])('drops unsupported or default values from %o', (search) => {
    expect(normalizeProblemsSearch(search)).toEqual({})
  })
})

describe('problem labels', () => {
  it('uses readable labels for domains and combined task types', () => {
    expect(getDomainLabel('hr-recruiting')).toBe('HR & recruiting')
    expect(getTaskTypeLabels('bug-fix+feature-extension')).toEqual([
      'Bug fix',
      'Feature extension',
    ])
  })

  it('keeps unknown values visible rather than rendering blank metadata', () => {
    expect(getDomainLabel('new-domain')).toBe('new-domain')
    expect(getTaskTypeLabels('new-task')).toEqual(['new-task'])
  })
})
