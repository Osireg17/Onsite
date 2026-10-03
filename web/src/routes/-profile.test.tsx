import {
  RouterProvider,
  createMemoryHistory,
  createRouter,
} from '@tanstack/react-router'
import { ClerkProvider } from '@clerk/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { routeTree } from '@/routeTree.gen'
import { ThemeProvider } from '@/hooks/useTheme'

const TEST_CLERK_PUBLISHABLE_KEY = 'pk_test_dGVzdC5jbGVyay5hY2NvdW50cy5kZXYk'

const { mockSignedIn } = vi.hoisted(() => ({
  mockSignedIn: { current: false },
}))

vi.mock('@clerk/react', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clerk/react')>()),
  Show: ({ children, when }: { children: React.ReactNode; when: string }) =>
    when === (mockSignedIn.current ? 'signed-in' : 'signed-out')
      ? children
      : null,
  RedirectToSignIn: () => <p>Redirecting to sign in</p>,
  UserButton: () => <button type="button">Account</button>,
  UserProfile: ({ path, routing }: { path?: string; routing?: string }) => (
    <div data-path={path} data-routing={routing}>
      Clerk account settings
    </div>
  ),
}))

vi.mock('@/components/profile/ProfilePage', () => ({
  ProfilePage: () => <h1>Your profile</h1>,
}))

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
}

describe('profile routes', () => {
  afterEach(() => {
    mockSignedIn.current = false
  })

  it.each(['/profile', '/profile/account'])(
    'redirects a signed-out visitor from %s',
    async (path) => {
      await renderRoute(path)

      expect(screen.getByText('Redirecting to sign in')).toBeInTheDocument()
      expect(
        screen.queryByRole('heading', { name: 'Your profile' }),
      ).not.toBeInTheDocument()
    },
  )

  it('renders the custom profile for a signed-in user', async () => {
    mockSignedIn.current = true
    await renderRoute('/profile')

    expect(
      screen.getByRole('heading', { name: 'Your profile' }),
    ).toBeInTheDocument()
  })

  it('mounts Clerk account security with path routing for signed-in users', async () => {
    mockSignedIn.current = true
    await renderRoute('/profile/account')

    const accountSettings = screen.getByText('Clerk account settings')
    expect(accountSettings).toHaveAttribute('data-path', '/profile/account')
    expect(accountSettings).toHaveAttribute('data-routing', 'path')
  })
})
