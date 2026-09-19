import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  useRouter,
} from '@tanstack/react-router'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { ClerkProvider } from '@clerk/react'
import { describe, expect, it } from 'vitest'
import { ErrorState } from '@/components/states/ErrorState'
import { routeTree } from '@/routeTree.gen'
import { ThemeProvider } from '@/hooks/useTheme'

const TEST_CLERK_PUBLISHABLE_KEY = 'pk_test_dGVzdC5jbGVyay5hY2NvdW50cy5kZXYk'

function TestErrorComponent() {
  const router = useRouter()
  return <ErrorState onRetry={() => void router.invalidate()} />
}

describe('app route states', () => {
  it('renders an unknown nested URL inside the app shell and routes home', async () => {
    const history = createMemoryHistory({ initialEntries: ['/missing/nested'] })
    const router = createRouter({ routeTree, history })
    await router.load()

    render(
      <ThemeProvider>
        <ClerkProvider publishableKey={TEST_CLERK_PUBLISHABLE_KEY}>
          <RouterProvider router={router} />
        </ClerkProvider>
      </ThemeProvider>,
    )

    expect(
      screen.getByRole('heading', { name: 'Page not found' }),
    ).toBeInTheDocument()
    expect(screen.getAllByText('Onsite')).toHaveLength(2)

    fireEvent.click(screen.getByRole('link', { name: 'Go home' }))
    await waitFor(() => expect(history.location.pathname).toBe('/'))
  })

  it('keeps a safe recovery path after repeated non-Error failures', async () => {
    let attempts = 0
    const rootRoute = createRootRoute({
      component: Outlet,
      errorComponent: TestErrorComponent,
    })
    const failingRoute = createRoute({
      getParentRoute: () => rootRoute,
      path: '/',
      loader: () => {
        attempts += 1
        throw 'private loader failure'
      },
      component: () => null,
    })
    const router = createRouter({
      routeTree: rootRoute.addChildren([failingRoute]),
      history: createMemoryHistory({ initialEntries: ['/'] }),
    })
    await router.load()

    render(<RouterProvider router={router} />)

    expect(
      screen.getByRole('heading', { name: 'Something went wrong' }),
    ).toBeInTheDocument()
    expect(screen.queryByText('private loader failure')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    await waitFor(() => expect(attempts).toBeGreaterThan(1))

    expect(
      screen.getByRole('heading', { name: 'Something went wrong' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Go home' })).toBeInTheDocument()
  })
})
