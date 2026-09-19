import * as React from 'react'
import {
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, type RenderOptions } from '@testing-library/react'
import { ClerkProvider } from '@clerk/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { ThemeProvider } from '@/hooks/useTheme'

// A syntactically valid but non-functional test-mode key — no network calls
// to Clerk happen in unit tests, this only satisfies ClerkProvider's prop
// validation. Mock '@clerk/react' per-test to control auth state.
const TEST_CLERK_PUBLISHABLE_KEY = 'pk_test_dGVzdC5jbGVyay5hY2NvdW50cy5kZXYk'

export async function renderWithRouter(
  ui: React.ReactElement,
  options?: Omit<RenderOptions, 'wrapper'>,
) {
  const rootRoute = createRootRoute({
    component: () => (
      <ThemeProvider>
        <ClerkProvider publishableKey={TEST_CLERK_PUBLISHABLE_KEY}>
          <QueryClientProvider client={new QueryClient()}>
            {ui}
          </QueryClientProvider>
        </ClerkProvider>
      </ThemeProvider>
    ),
  })
  const router = createRouter({
    routeTree: rootRoute,
    scrollRestoration: false,
  })
  await router.load()
  return render(<RouterProvider router={router} />, options)
}

export * from '@testing-library/react'
