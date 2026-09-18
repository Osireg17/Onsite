import {
  RouterProvider,
  createMemoryHistory,
  createRouter,
} from '@tanstack/react-router'
import { ClerkProvider } from '@clerk/clerk-react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { routeTree } from '@/routeTree.gen'
import { ApiError } from '@/lib/api'
import type { ProblemFile, SubmissionResult } from '@/lib/types'

const TEST_CLERK_PUBLISHABLE_KEY = 'pk_test_dGVzdC5jbGVyay5hY2NvdW50cy5kZXYk'

const { mockUseProblem, mockMutate } = vi.hoisted(() => ({
  mockUseProblem: vi.fn(),
  mockMutate: vi.fn(),
}))

vi.mock('@/lib/queries/problems', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/queries/problems')>()),
  useProblem: mockUseProblem,
  useSubmitCode: () => ({ mutate: mockMutate }),
}))

vi.mock('@clerk/clerk-react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/clerk-react')>()),
  SignedIn: ({ children }: { children: React.ReactNode }) => children,
  SignedOut: () => null,
  RedirectToSignIn: () => null,
  UserButton: () => <button type="button">Account</button>,
}))

// Monaco loads its worker bundle from a CDN, which jsdom cannot do. The editor
// is not what these tests assert on — the surrounding layout is.
vi.mock('@monaco-editor/react', () => ({
  default: () => <div data-testid="monaco" />,
}))

const files: ProblemFile[] = [
  {
    path: 'inventory.py',
    content: 'class Inventory:\n    pass\n',
    role: 'starter',
  },
  {
    path: 'tests/test_inventory.py',
    content: 'def test_x(): ...\n',
    role: 'test',
  },
  {
    path: 'README.md',
    content: '# Spec\n\nReserve every SKU.\n',
    role: 'spec',
  },
]

function makeResult(): SubmissionResult {
  return {
    id: '00000000-0000-0000-0000-000000000001' as SubmissionResult['id'],
    problem_id:
      '00000000-0000-0000-0000-000000000002' as SubmissionResult['problem_id'],
    status: 'completed',
    status_description: '',
    passed: false,
    cases: [
      {
        test_id: 'tests/test_inventory.py::test_x',
        path: 'tests/test_inventory.py',
        name: 'test_reserve_rejects_unknown_sku',
        passed: false,
        message: 'AssertionError',
      },
    ],
    created_at: '2026-09-14T00:00:00Z',
  }
}

function makePassingResult(): SubmissionResult {
  return {
    ...makeResult(),
    passed: true,
    cases: [
      {
        test_id: 'tests/test_inventory.py::test_x',
        path: 'tests/test_inventory.py',
        name: 'test_reserve_rejects_unknown_sku',
        passed: true,
      },
    ],
  }
}

async function renderRoute(initialEntry: string) {
  const history = createMemoryHistory({ initialEntries: [initialEntry] })
  const router = createRouter({ routeTree, history, scrollRestoration: false })
  await router.load()

  render(
    <ClerkProvider publishableKey={TEST_CLERK_PUBLISHABLE_KEY}>
      <QueryClientProvider client={new QueryClient()}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ClerkProvider>,
  )

  return router
}

function drawerToggle() {
  return screen.getByRole('button', { name: /test results/i })
}

describe('problem workspace layout', () => {
  beforeEach(() => {
    mockUseProblem.mockReset()
    mockMutate.mockReset()
    mockUseProblem.mockReturnValue({
      data: { id: 'problem-1', files },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    })
  })

  it('starts with the results drawer collapsed but visible', async () => {
    await renderRoute('/problems/problem-1')

    expect(await screen.findByText(/test results/i)).toBeInTheDocument()
    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'false')
  })

  it('expands the drawer when tests are run', async () => {
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'true')
    expect(mockMutate).toHaveBeenCalledTimes(1)
    expect(screen.queryByText('Submission failed')).not.toBeInTheDocument()
  })

  it('does not show a toast when a completed submission passes', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onSuccess(makePassingResult())
      opts.onSettled()
    })
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(screen.getAllByText('All 1 tests passed')).toHaveLength(2)
    expect(screen.queryByText('Submission failed')).not.toBeInTheDocument()
  })

  it('does not show a toast when a completed submission fails tests', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onSuccess(makeResult())
      opts.onSettled()
    })
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(
      screen.getByText('test_reserve_rejects_unknown_sku'),
    ).toBeInTheDocument()
    expect(screen.queryByText('Submission failed')).not.toBeInTheDocument()
  })

  it('shows sanitized client-error detail when the submission request fails', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(
        new ApiError(400, '  invalid   candidate file\nstack detail'),
      )
      opts.onSettled()
    })
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(await screen.findByText('Submission failed')).toBeInTheDocument()
    expect(screen.getByText('invalid candidate file')).toBeInTheDocument()
    expect(screen.queryByText('stack detail')).not.toBeInTheDocument()
  })

  it('caps oversized client-error detail', async () => {
    const oversizedMessage = 'x'.repeat(200)
    const cappedMessage = `${'x'.repeat(159)}…`
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(new ApiError(400, oversizedMessage))
      opts.onSettled()
    })
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(await screen.findByText(cappedMessage)).toBeInTheDocument()
    expect(screen.queryByText(oversizedMessage)).not.toBeInTheDocument()
  })

  it('does not expose server-error detail', async () => {
    const internalDetail = `database credentials: ${'secret'.repeat(100)}`
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(new ApiError(500, internalDetail))
      opts.onSettled()
    })
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(
      await screen.findByText(
        "We couldn't submit your code. Please try again.",
      ),
    ).toBeInTheDocument()
    expect(screen.queryByText(internalDetail)).not.toBeInTheDocument()
  })

  it('shows fallback detail when an unknown submission error occurs', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(new TypeError('Failed to fetch'))
      opts.onSettled()
    })
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(await screen.findByText('Submission failed')).toBeInTheDocument()
    expect(
      screen.getByText("We couldn't submit your code. Please try again."),
    ).toBeInTheDocument()
  })

  it('lets the candidate collapse the drawer again after a run', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onSuccess(makeResult())
      opts.onSettled()
    })
    await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))
    expect(
      screen.getByText('test_reserve_rejects_unknown_sku'),
    ).toBeInTheDocument()

    fireEvent.click(drawerToggle())

    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'false')
    expect(
      screen.queryByText('test_reserve_rejects_unknown_sku'),
    ).not.toBeInTheDocument()
  })

  it('resets the drawer to collapsed when navigating to another problem', async () => {
    const router = await renderRoute('/problems/problem-1')

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))
    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'true')

    mockUseProblem.mockReturnValue({
      data: { id: 'problem-2', files },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    })
    await router.navigate({ to: '/problems/$id', params: { id: 'problem-2' } })

    await waitFor(() =>
      expect(drawerToggle()).toHaveAttribute('aria-expanded', 'false'),
    )
  })

  it('omits the marketing footer on the full-bleed workspace route', async () => {
    await renderRoute('/problems/problem-1')

    await screen.findByText(/test results/i)
    expect(screen.queryByRole('contentinfo')).not.toBeInTheDocument()
  })
})
