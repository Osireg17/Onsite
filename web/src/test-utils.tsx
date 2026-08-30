import * as React from 'react'
import { createRootRoute, createRouter, RouterProvider } from '@tanstack/react-router'
import { render, type RenderOptions } from '@testing-library/react'

export async function renderWithRouter(
  ui: React.ReactElement,
  options?: Omit<RenderOptions, 'wrapper'>,
) {
  const rootRoute = createRootRoute({
    component: () => <>{ui}</>,
  })
  const router = createRouter({ routeTree: rootRoute, scrollRestoration: false })
  await router.load()
  return render(<RouterProvider router={router} />, options)
}

export * from '@testing-library/react'
