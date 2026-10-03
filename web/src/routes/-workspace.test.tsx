import {
  RouterProvider,
  createMemoryHistory,
  createRouter,
} from '@tanstack/react-router'
import { ClerkProvider } from '@clerk/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  render,
  screen,
  fireEvent,
  waitFor,
  cleanup,
} from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { routeTree } from '@/routeTree.gen'
import { ThemeProvider } from '@/hooks/useTheme'
import { ApiError } from '@/lib/api'
import type { ProblemFile, SubmissionResult } from '@/lib/types'

const TEST_CLERK_PUBLISHABLE_KEY = 'pk_test_dGVzdC5jbGVyay5hY2NvdW50cy5kZXYk'
const PROBLEM_ID = '550e8400-e29b-41d4-a716-446655440001'
const OTHER_PROBLEM_ID = '550e8400-e29b-41d4-a716-446655440002'

const { mockUseProblem, mockMutate, mockRunMutate, mockUseSubmissionHistory } =
  vi.hoisted(() => ({
    mockUseProblem: vi.fn(),
    mockMutate: vi.fn(),
    mockRunMutate: vi.fn(),
    mockUseSubmissionHistory: vi.fn(),
  }))

vi.mock('@/lib/queries/problems', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/queries/problems')>()),
  useProblem: mockUseProblem,
  useSubmitCode: () => ({ mutate: mockMutate }),
  useRunTests: () => ({ mutate: mockRunMutate }),
  useSubmissionHistory: mockUseSubmissionHistory,
}))

vi.mock('@clerk/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/react')>()),
  Show: ({ children, when }: { children: React.ReactNode; when: string }) =>
    when === 'signed-in' ? children : null,
  RedirectToSignIn: () => null,
  UserButton: () => <button type="button">Account</button>,
  useUser: () => ({ isLoaded: true, isSignedIn: true, user: { id: 'user-1' } }),
}))

// Monaco loads its worker bundle from a CDN, which jsdom cannot do. A textarea
// stands in for it so tests can fire a change and read back the seeded value.
vi.mock('@monaco-editor/react', () => ({
  default: ({
    defaultValue,
    onChange,
  }: {
    defaultValue?: string
    onChange?: (value: string | undefined) => void
  }) => (
    <textarea
      data-testid="monaco"
      defaultValue={defaultValue}
      onChange={(e) => onChange?.(e.target.value)}
    />
  ),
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
    <ThemeProvider>
      <ClerkProvider publishableKey={TEST_CLERK_PUBLISHABLE_KEY}>
        <QueryClientProvider client={new QueryClient()}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </ClerkProvider>
    </ThemeProvider>,
  )

  return router
}

function drawerToggle() {
  return screen.getByRole('button', { name: /test results/i })
}

describe('problem workspace layout', () => {
  beforeEach(() => {
    localStorage.clear()
    mockUseProblem.mockReset()
    mockMutate.mockReset()
    mockRunMutate.mockReset()
    mockUseSubmissionHistory.mockReset()
    mockUseProblem.mockReturnValue({
      data: { id: PROBLEM_ID, files },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    })
    mockUseSubmissionHistory.mockReturnValue({
      data: {
        data: [
          {
            id: 'submission-1',
            passed: true,
            language: 'python',
            created_at: new Date().toISOString(),
          },
        ],
        total: 1,
        limit: 20,
        offset: 0,
      },
      isLoading: false,
      isFetching: false,
      isError: false,
      refetch: vi.fn(),
    })
  })

  it('renders 404 for a malformed id without starting a query', async () => {
    await renderRoute('/problems/not-a-uuid')

    expect(
      screen.getByRole('heading', { name: 'Page not found' }),
    ).toBeInTheDocument()
    expect(mockUseProblem).not.toHaveBeenCalled()
  })

  it('renders 404 for a valid id that the API cannot find', async () => {
    mockUseProblem.mockReturnValue({
      data: undefined,
      isPending: false,
      isError: true,
      error: new ApiError(404, 'problem not found'),
      refetch: vi.fn(),
    })

    await renderRoute(`/problems/${PROBLEM_ID}`)

    expect(
      screen.getByRole('heading', { name: 'Page not found' }),
    ).toBeInTheDocument()
  })

  it('blocks editing and grading when the problem has no starter file', async () => {
    mockUseProblem.mockReturnValue({
      data: {
        id: PROBLEM_ID,
        files: files.filter((file) => file.role !== 'starter'),
      },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    })

    await renderRoute(`/problems/${PROBLEM_ID}`)

    expect(
      screen.getByRole('heading', { name: 'Problem unavailable' }),
    ).toBeInTheDocument()
    expect(screen.queryByTestId('monaco')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Run Tests' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Submit' })).toBeDisabled()
    expect(mockRunMutate).not.toHaveBeenCalled()
    expect(mockMutate).not.toHaveBeenCalled()
  })

  it('shows the same unavailable state for an older invalid server record', async () => {
    mockUseProblem.mockReturnValue({
      data: undefined,
      isPending: false,
      isError: true,
      error: new ApiError(409, 'problem unavailable'),
      refetch: vi.fn(),
    })

    await renderRoute(`/problems/${PROBLEM_ID}`)

    expect(
      screen.getByRole('heading', { name: 'Problem unavailable' }),
    ).toBeInTheDocument()
  })

  it('opens on the Problem tab when the problem has a statement', async () => {
    mockUseProblem.mockReturnValue({
      data: {
        id: PROBLEM_ID,
        files: [
          ...files,
          {
            path: 'PROBLEM.md',
            content: 'Fix `Inventory.reserve`.',
            role: 'problem',
          },
        ],
      },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    expect(screen.getByRole('tab', { name: 'Problem' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    expect(screen.getByText('Inventory.reserve')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: 'README' }))
    expect(screen.getByText('Reserve every SKU.')).toBeInTheDocument()
  })

  it('opens on the README for problems that predate statements', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)

    expect(
      screen.queryByRole('tab', { name: 'Problem' }),
    ).not.toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'README' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    expect(screen.getByText('Reserve every SKU.')).toBeInTheDocument()
  })

  it('does not fetch the attempt history until the tab is opened', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)

    // The hook is always called; what matters is that it is called disabled,
    // so no request goes out for a pane the candidate never looked at.
    expect(mockUseSubmissionHistory).toHaveBeenCalledWith(PROBLEM_ID, 1, false)

    fireEvent.click(screen.getByRole('tab', { name: 'History' }))

    await waitFor(() =>
      expect(mockUseSubmissionHistory).toHaveBeenCalledWith(
        PROBLEM_ID,
        1,
        true,
      ),
    )
  })

  it('shows past attempts in the history tab', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)
    fireEvent.click(screen.getByRole('tab', { name: 'History' }))

    expect(await screen.findByText('Passed')).toBeInTheDocument()
    expect(screen.getByText('1 attempt')).toBeInTheDocument()
  })

  it('returns to the first page of history after a new submission', async () => {
    mockUseSubmissionHistory.mockReturnValue({
      data: { data: [], total: 45, limit: 20, offset: 20 },
      isLoading: false,
      isFetching: false,
      isError: false,
      refetch: vi.fn(),
    })

    await renderRoute(`/problems/${PROBLEM_ID}`)
    fireEvent.click(screen.getByRole('tab', { name: 'History' }))
    fireEvent.click(screen.getByRole('button', { name: 'Go to next page' }))

    await waitFor(() =>
      expect(mockUseSubmissionHistory).toHaveBeenCalledWith(
        PROBLEM_ID,
        2,
        true,
      ),
    )

    fireEvent.click(screen.getByRole('button', { name: 'Submit' }))
    const onSuccess = mockMutate.mock.calls.at(-1)?.[1]?.onSuccess
    onSuccess?.(makeResult())

    // The attempt just made is the newest, so it is on page 1 — staying on
    // page 2 would show a list that doesn't contain it.
    await waitFor(() =>
      expect(mockUseSubmissionHistory).toHaveBeenLastCalledWith(
        PROBLEM_ID,
        1,
        true,
      ),
    )
  })

  it('starts with the results drawer collapsed but visible', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)

    expect(await screen.findByText(/test results/i)).toBeInTheDocument()
    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'false')
  })

  it('expands the drawer and calls the ephemeral run endpoint on Run Tests', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'true')
    // Run Tests grades without saving — the run mutation fires, never submit.
    expect(mockRunMutate).toHaveBeenCalledTimes(1)
    expect(mockMutate).not.toHaveBeenCalled()
    expect(screen.queryByText('Run failed')).not.toBeInTheDocument()
  })

  it('saves the latest edit before a run can receive a 401', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)
    fireEvent.change(await screen.findByTestId('monaco'), {
      target: { value: 'latest edit' },
    })

    fireEvent.click(screen.getByRole('button', { name: 'Run Tests' }))

    expect(
      JSON.parse(
        localStorage.getItem(`onsite-draft:user-1:${PROBLEM_ID}`) ?? '{}',
      ),
    ).toEqual({ 'inventory.py': 'latest edit' })

    cleanup()
    await renderRoute(`/problems/${PROBLEM_ID}`)
    expect(
      ((await screen.findByTestId('monaco')) as HTMLTextAreaElement).value,
    ).toBe('latest edit')
  })

  it('calls the submit endpoint on Submit, not the run endpoint', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'true')
    expect(mockMutate).toHaveBeenCalledTimes(1)
    expect(mockRunMutate).not.toHaveBeenCalled()
  })

  it('does not show a toast when a completed submission passes', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onSuccess(makePassingResult())
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

    expect(screen.getAllByText('All 1 tests passed')).toHaveLength(2)
    expect(screen.queryByText('Submission failed')).not.toBeInTheDocument()
  })

  it('does not show a toast when a completed submission fails tests', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onSuccess(makeResult())
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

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
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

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
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

    expect(await screen.findByText(cappedMessage)).toBeInTheDocument()
    expect(screen.queryByText(oversizedMessage)).not.toBeInTheDocument()
  })

  it('does not expose server-error detail', async () => {
    const internalDetail = `database credentials: ${'secret'.repeat(100)}`
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(new ApiError(500, internalDetail))
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

    expect(
      await screen.findByText(
        "We couldn't submit your code. Please try again.",
      ),
    ).toBeInTheDocument()
    expect(screen.queryByText(internalDetail)).not.toBeInTheDocument()
  })

  it('shows retry guidance and re-enables both actions after a submit timeout', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(new ApiError(502, 'tests took too long to run'))
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

    expect(
      await screen.findByText(
        'Tests took too long to run. Please run them again.',
      ),
    ).toBeInTheDocument()
    // Either action in flight disables both, so a failure has to release both.
    expect(screen.getByRole('button', { name: 'Run Tests' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Submit' })).toBeEnabled()
    expect(
      screen.queryByText('grading service unavailable, please resubmit'),
    ).not.toBeInTheDocument()
  })

  it('shows the same timeout guidance when an ephemeral run times out', async () => {
    mockRunMutate.mockImplementation((_vars, opts) => {
      opts.onError(new ApiError(502, 'tests took too long to run'))
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))

    expect(await screen.findByText('Run failed')).toBeInTheDocument()
    expect(
      screen.getByText('Tests took too long to run. Please run them again.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Run Tests' })).toBeEnabled()
  })

  it('keeps generic retry copy for a non-timeout grading 502', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(
        new ApiError(502, 'grading service unavailable, please resubmit'),
      )
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

    expect(
      await screen.findByText(
        "We couldn't submit your code. Please try again.",
      ),
    ).toBeInTheDocument()
    expect(
      screen.queryByText('grading service unavailable, please resubmit'),
    ).not.toBeInTheDocument()
  })

  it('shows fallback detail when an unknown submission error occurs', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onError(new TypeError('Failed to fetch'))
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Submit' }))

    expect(await screen.findByText('Submission failed')).toBeInTheDocument()
    expect(
      screen.getByText("We couldn't submit your code. Please try again."),
    ).toBeInTheDocument()
  })

  it('lets the candidate collapse the drawer again after a run', async () => {
    mockRunMutate.mockImplementation((_vars, opts) => {
      opts.onSuccess(makeResult())
      opts.onSettled()
    })
    await renderRoute(`/problems/${PROBLEM_ID}`)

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
    const router = await renderRoute(`/problems/${PROBLEM_ID}`)

    fireEvent.click(await screen.findByRole('button', { name: 'Run Tests' }))
    expect(drawerToggle()).toHaveAttribute('aria-expanded', 'true')

    mockUseProblem.mockReturnValue({
      data: { id: OTHER_PROBLEM_ID, files },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    })
    await router.navigate({
      to: '/problems/$id',
      params: { id: OTHER_PROBLEM_ID },
    })

    await waitFor(() =>
      expect(drawerToggle()).toHaveAttribute('aria-expanded', 'false'),
    )
  })

  it('omits the marketing footer on the full-bleed workspace route', async () => {
    await renderRoute(`/problems/${PROBLEM_ID}`)

    await screen.findByText(/test results/i)
    expect(screen.queryByRole('contentinfo')).not.toBeInTheDocument()
  })

  const STARTER = 'class Inventory:\n    pass\n'

  it('restores the candidate draft after the workspace unmounts and remounts', async () => {
    const edited = 'class Inventory:\n    reserved = True\n'

    await renderRoute(`/problems/${PROBLEM_ID}`)
    fireEvent.change(await screen.findByTestId('monaco'), {
      target: { value: edited },
    })

    // Unmount → the flush effect writes the pending draft to localStorage.
    cleanup()

    await renderRoute(`/problems/${PROBLEM_ID}`)
    const restored = (await screen.findByTestId(
      'monaco',
    )) as HTMLTextAreaElement
    expect(restored.value).toBe(edited)
    expect(restored.value).not.toBe(STARTER)
  })

  it('clears the saved draft when the candidate reverts to the server starter', async () => {
    // First persist a real draft: edit, then unmount so the flush writes it.
    await renderRoute(`/problems/${PROBLEM_ID}`)
    fireEvent.change(await screen.findByTestId('monaco'), {
      target: { value: 'class Inventory:\n    reserved = True\n' },
    })
    cleanup()

    // Remount loads that draft; now revert exactly back to the starter.
    await renderRoute(`/problems/${PROBLEM_ID}`)
    const editor = (await screen.findByTestId('monaco')) as HTMLTextAreaElement
    expect(editor.value).not.toBe(STARTER) // the draft is in effect
    fireEvent.change(editor, { target: { value: STARTER } })
    cleanup()

    // A later remount must show the starter, not the reverted-away draft.
    await renderRoute(`/problems/${PROBLEM_ID}`)
    const restored = (await screen.findByTestId(
      'monaco',
    )) as HTMLTextAreaElement
    expect(restored.value).toBe(STARTER)
  })

  it('arms a beforeunload flush only after a change, and removes it on unmount', async () => {
    const addSpy = vi.spyOn(window, 'addEventListener')
    const removeSpy = vi.spyOn(window, 'removeEventListener')

    await renderRoute(`/problems/${PROBLEM_ID}`)
    const editor = await screen.findByTestId('monaco')

    expect(addSpy).not.toHaveBeenCalledWith(
      'beforeunload',
      expect.any(Function),
    )

    fireEvent.change(editor, { target: { value: `${STARTER}# edited\n` } })

    await waitFor(() =>
      expect(addSpy).toHaveBeenCalledWith('beforeunload', expect.any(Function)),
    )

    cleanup()
    expect(removeSpy).toHaveBeenCalledWith('beforeunload', expect.any(Function))

    addSpy.mockRestore()
    removeSpy.mockRestore()
  })

  it('clears the saved draft once a submission passes', async () => {
    mockMutate.mockImplementation((_vars, opts) => {
      opts.onSuccess(makePassingResult())
      opts.onSettled()
    })

    await renderRoute(`/problems/${PROBLEM_ID}`)
    fireEvent.change(await screen.findByTestId('monaco'), {
      target: { value: 'class Inventory:\n    solved = True\n' },
    })

    // The draft clears on a passing Submit — the ephemeral Run Tests does not
    // touch it (Run Tests and Submit were split in #52).
    fireEvent.click(screen.getByRole('button', { name: 'Submit' }))

    // Unmount after the pass must NOT resurrect the cleared draft.
    cleanup()

    await renderRoute(`/problems/${PROBLEM_ID}`)
    const restored = (await screen.findByTestId(
      'monaco',
    )) as HTMLTextAreaElement
    expect(restored.value).toBe(STARTER)
  })
})
