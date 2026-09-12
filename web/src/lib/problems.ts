export const DIFFICULTIES = ['easy', 'medium', 'hard'] as const

export type Difficulty = (typeof DIFFICULTIES)[number]

export const DOMAINS = [
  { value: 'fintech', label: 'Fintech' },
  { value: 'healthcare', label: 'Healthcare' },
  { value: 'ecommerce', label: 'E-commerce' },
  { value: 'logistics', label: 'Logistics' },
  { value: 'social-media', label: 'Social media' },
  { value: 'edtech', label: 'Edtech' },
  { value: 'travel', label: 'Travel' },
  { value: 'hr-recruiting', label: 'HR & recruiting' },
  { value: 'real-estate', label: 'Real estate' },
  { value: 'devtools-saas', label: 'DevTools SaaS' },
] as const

export type Domain = (typeof DOMAINS)[number]['value']

export interface ProblemsSearch {
  difficulty?: Difficulty
  domain?: Domain
  page?: number
}

const difficultyValues = new Set<string>(DIFFICULTIES)
const domainValues = new Set<string>(DOMAINS.map(({ value }) => value))

export function normalizeProblemsSearch(search: unknown): ProblemsSearch {
  if (!search || typeof search !== 'object') {
    return {}
  }

  const rawSearch = search as Record<string, unknown>
  const normalized: ProblemsSearch = {}

  if (
    typeof rawSearch.difficulty === 'string' &&
    difficultyValues.has(rawSearch.difficulty)
  ) {
    normalized.difficulty = rawSearch.difficulty as Difficulty
  }

  if (
    typeof rawSearch.domain === 'string' &&
    domainValues.has(rawSearch.domain)
  ) {
    normalized.domain = rawSearch.domain as Domain
  }

  const page =
    typeof rawSearch.page === 'number'
      ? rawSearch.page
      : typeof rawSearch.page === 'string' && rawSearch.page.trim() !== ''
        ? Number(rawSearch.page)
        : Number.NaN

  if (Number.isSafeInteger(page) && page > 1) {
    normalized.page = page
  }

  return normalized
}

export function getDomainLabel(domain: string): string {
  return DOMAINS.find(({ value }) => value === domain)?.label ?? domain
}

const taskTypeLabels: Record<string, string> = {
  'bug-fix': 'Bug fix',
  'stub-completion': 'Stub completion',
  'feature-extension': 'Feature extension',
}

export function getTaskTypeLabels(taskTypes: string): string[] {
  return taskTypes
    .split('+')
    .filter(Boolean)
    .map((taskType) => taskTypeLabels[taskType] ?? taskType)
}
