import {
  RouterProvider,
  createMemoryHistory,
  createRouter,
} from '@tanstack/react-router'
import { ClerkProvider } from '@clerk/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { routeTree } from '@/routeTree.gen'
import { ThemeProvider } from '@/hooks/useTheme'

const TEST_CLERK_PUBLISHABLE_KEY = 'pk_test_dGVzdC5jbGVyay5hY2NvdW50cy5kZXYk'

const { mockUseProblems } = vi.hoisted(() => ({
  mockUseProblems: vi.fn(),
}))

vi.mock('@/lib/queries/problems', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/queries/problems')>()),
  useProblems: mockUseProblems,
}))

vi.mock('@clerk/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/react')>()),
  Show: ({ children, when }: { children: React.ReactNode; when: string }) =>
    when === 'signed-in' ? children : null,
  RedirectToSignIn: () => null,
  UserButton: () => <button type="button">Account</button>,
}))

const response = {
  data: [
    {
      id: 'problem-1',
      domain: 'fintech',
      task_types: 'bug-fix',
      difficulty: 'easy',
      created_at: '2026-09-12T12:00:00Z',
    },
  ],
  total: 21,
  limit: 20,
  offset: 0,
}

function queryResult() {
  return {
    data: response,
    isPlaceholderData: false,
    isPending: false,
    isFetching: false,
    isError: false,
    refetch: vi.fn(),
  }
}

async function renderProblemsRoute(initialEntry: string) {
  const history = createMemoryHistory({ initialEntries: [initialEntry] })
  const router = createRouter({ routeTree, history, scrollRestoration: false })
  await router.load()

  render(
    <ThemeProvider>
      <ClerkProvider publishableKey={TEST_CLERK_PUBLISHABLE_KEY}>
        <QueryClientProvider client={new QueryClient()}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </ClerkProvider>
    </ThemeProvider>,
  )

  return history
}

describe('/problems search state', () => {
  beforeEach(() => {
    mockUseProblems.mockReset()
    mockUseProblems.mockReturnValue(queryResult())
  })

  it('normalizes unsupported shared URL values before querying', async () => {
    await renderProblemsRoute(
      '/problems?difficulty=extreme&domain=unknown&page=-3',
    )

    expect(
      await screen.findByRole('heading', { name: 'Problem library' }),
    ).toBeInTheDocument()
    expect(mockUseProblems).toHaveBeenCalledWith({
      difficulty: undefined,
      domain: undefined,
      page: 1,
    })
    expect(screen.getByRole('button', { name: 'All' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(screen.getByLabelText('Domain')).toHaveValue('')
  })

  it('replaces an out-of-range page with the last available page', async () => {
    const history = await renderProblemsRoute('/problems?page=99')

    await waitFor(() => expect(history.location.href).toBe('/problems?page=2'))
    expect(mockUseProblems).toHaveBeenLastCalledWith({
      difficulty: undefined,
      domain: undefined,
      page: 2,
    })
    expect(screen.getByText('Page 2 of 2')).toBeInTheDocument()
  })

  it('normalizes an out-of-range filtered page with zero matches to page one', async () => {
    mockUseProblems.mockReturnValue({
      ...queryResult(),
      data: { data: [], total: 0, limit: 20, offset: 1960 },
    })

    const history = await renderProblemsRoute(
      '/problems?difficulty=hard&page=99',
    )

    await waitFor(() =>
      expect(history.location.href).toBe('/problems?difficulty=hard'),
    )
    expect(mockUseProblems).toHaveBeenLastCalledWith({
      difficulty: 'hard',
      domain: undefined,
      page: 1,
    })
    expect(
      screen.getByRole('heading', { name: 'No matching problems' }),
    ).toBeInTheDocument()
  })
})
