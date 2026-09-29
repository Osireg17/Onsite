import {
  RouterProvider,
  createMemoryHistory,
  createRouter,
} from '@tanstack/react-router'
import { ClerkProvider } from '@clerk/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { routeTree } from '@/routeTree.gen'
import { ThemeProvider } from '@/hooks/useTheme'

const TEST_CLERK_PUBLISHABLE_KEY = 'pk_test_dGVzdC5jbGVyay5hY2NvdW50cy5kZXYk'

const { mockSignedIn, signOut, client } = vi.hoisted(() => ({
  mockSignedIn: { current: false },
  signOut: vi.fn(),
  client: { GET: vi.fn(), POST: vi.fn() },
}))

vi.mock('@clerk/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/react')>()),
  Show: ({ children, when }: { children: React.ReactNode; when: string }) =>
    when === (mockSignedIn.current ? 'signed-in' : 'signed-out')
      ? children
      : null,
  SignIn: () => <div>Clerk sign in</div>,
  UserButton: () => <button type="button">Account</button>,
  useClerk: () => ({ signOut }),
}))

vi.mock('@/lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/lib/api')>()),
  useAdminClient: () => client,
}))

const run = {
  id: 'r1',
  correlation_id: 'c1',
  status: 'failed',
  domain: 'social-media',
  task_types: 'bug-fix',
  difficulty: 'easy',
  failure: 'generator exploded',
  qa_reasons: [],
  qa_categories: [],
  created_at: '2026-01-02T03:04:05Z',
}

function respond(overrides?: { runs?: unknown[]; total?: number }) {
  const runs = overrides?.runs ?? [run]
  client.GET.mockImplementation(async (path: string) => ({
    data:
      path === '/runs'
        ? { data: runs, total: overrides?.total ?? runs.length }
        : {
            data: [
              {
                id: 'p1',
                title: 'Rate limiter',
                domain: 'social-media',
                task_types: 'bug-fix+stub-completion',
                difficulty: 'easy',
                created_at: '2026-01-02T03:04:05Z',
              },
            ],
            total: 1,
          },
    response: new Response(),
  }))
}

async function renderAdmin() {
  const history = createMemoryHistory({ initialEntries: ['/admin'] })
  const router = createRouter({ routeTree, history, scrollRestoration: false })
  await router.load()
  // The hooks keep react-query's retry count (except for 403); shrink the
  // backoff so a failing query settles quickly.
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retryDelay: 1 } },
  })

  render(
    <ThemeProvider>
      <ClerkProvider publishableKey={TEST_CLERK_PUBLISHABLE_KEY}>
        <QueryClientProvider client={queryClient}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </ClerkProvider>
    </ThemeProvider>,
  )
  return router
}

beforeEach(() => {
  client.GET.mockReset()
  client.POST.mockReset()
  signOut.mockReset()
})

afterEach(() => {
  mockSignedIn.current = false
})

describe('/admin', () => {
  it('shows the inline sign-in to a signed-out visitor and fetches nothing', async () => {
    await renderAdmin()

    expect(await screen.findByText('Clerk sign in')).toBeInTheDocument()
    expect(client.GET).not.toHaveBeenCalled()
  })

  it('renders both tables for an admin', async () => {
    mockSignedIn.current = true
    respond()
    await renderAdmin()

    expect(await screen.findByText('Rate limiter')).toBeInTheDocument()
    expect(screen.getByText('generator exploded')).toBeInTheDocument()
    expect(screen.getByText('failed')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Generate problems' }),
    ).toBeEnabled()
  })

  it('redirects a non-admin home without ever rendering admin UI', async () => {
    mockSignedIn.current = true
    client.GET.mockResolvedValue({
      error: { title: 'Forbidden', status: 403 },
      response: new Response(null, { status: 403 }),
    })
    const router = await renderAdmin()

    await waitFor(() => expect(router.state.location.pathname).toBe('/'))
    expect(screen.queryByText('Generation runs')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: /generate problems/i }),
    ).not.toBeInTheDocument()
  })

  it('shows an error state, not a redirect, on a server error', async () => {
    mockSignedIn.current = true
    client.GET.mockResolvedValue({
      error: { title: 'Server Error', status: 500 },
      response: new Response(null, { status: 500 }),
    })
    const router = await renderAdmin()

    expect(await screen.findByText('Something went wrong')).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/admin')
  })

  it('shows empty states when there are no runs or problems', async () => {
    mockSignedIn.current = true
    client.GET.mockResolvedValue({
      data: { data: [], total: 0 },
      response: new Response(),
    })
    await renderAdmin()

    expect(await screen.findByText('No runs yet')).toBeInTheDocument()
    expect(screen.getByText('No problems yet')).toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'Run pages' })).toBeNull()
  })

  it('pages runs with the right offset and disables prev/next at the ends', async () => {
    mockSignedIn.current = true
    respond({ total: 25 })
    await renderAdmin()
    await screen.findByText('Page 1 of 3')
    const runPages = screen.getByRole('navigation', { name: 'Run pages' })
    const prev = runPages.querySelector('[aria-label="Go to previous page"]')

    expect(prev).toBeDisabled()
    fireEvent.click(runPages.querySelector('[aria-label="Go to next page"]')!)

    await waitFor(() =>
      expect(client.GET).toHaveBeenCalledWith(
        '/runs',
        expect.objectContaining({
          params: { query: { limit: 10, offset: 10 } },
        }),
      ),
    )
  })

  it('reloads from page 1 with the chosen page size', async () => {
    mockSignedIn.current = true
    respond({ total: 25 })
    await renderAdmin()
    const select = await screen.findByLabelText('Run pages per page')

    expect(select).toHaveValue('10')
    fireEvent.change(select, { target: { value: '50' } })

    await waitFor(() =>
      expect(client.GET).toHaveBeenCalledWith(
        '/runs',
        expect.objectContaining({
          params: { query: { limit: 50, offset: 0 } },
        }),
      ),
    )
  })

  it('disables Generate while a run is active', async () => {
    mockSignedIn.current = true
    respond({ runs: [{ ...run, status: 'running', failure: undefined }] })
    await renderAdmin()

    expect(
      await screen.findByRole('button', { name: 'Run in progress' }),
    ).toBeDisabled()
  })

  it('keeps Generate disabled when the active run is not on the visible page', async () => {
    mockSignedIn.current = true
    respond({ total: 25 })
    const listed = client.GET.getMockImplementation()!
    // The visible page holds only finished runs; the newest run is in flight.
    client.GET.mockImplementation(
      async (
        path: string,
        init?: { params?: { query?: { limit?: number } } },
      ) =>
        path === '/runs' && init?.params?.query?.limit === 1
          ? {
              data: {
                data: [{ ...run, status: 'running', failure: undefined }],
                total: 25,
              },
              response: new Response(),
            }
          : listed(path, init),
    )
    await renderAdmin()

    expect(
      await screen.findByRole('button', { name: 'Run in progress' }),
    ).toBeDisabled()
    expect(screen.queryByText('running')).not.toBeInTheDocument()
  })

  it('starts generation from the button', async () => {
    mockSignedIn.current = true
    respond()
    client.POST.mockResolvedValue({
      data: { id: 'r2', status: 'queued' },
      response: new Response(),
    })
    await renderAdmin()

    fireEvent.click(
      await screen.findByRole('button', { name: 'Generate problems' }),
    )

    await waitFor(() => expect(client.POST).toHaveBeenCalledWith('/generate'))
  })

  it('signs out from the header button', async () => {
    mockSignedIn.current = true
    respond()
    await renderAdmin()

    fireEvent.click(await screen.findByRole('button', { name: 'Sign out' }))

    expect(signOut).toHaveBeenCalledWith({ redirectUrl: '/admin' })
  })
})
