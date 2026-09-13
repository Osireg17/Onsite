import { createRootRoute, Outlet, useRouter } from '@tanstack/react-router'
import { TanStackRouterDevtools } from '@tanstack/react-router-devtools'
import type { ReactNode } from 'react'
import { Nav } from '@/components/landing/Nav'
import { Footer } from '@/components/landing/Footer'
import { ErrorState } from '@/components/states/ErrorState'
import { NotFoundState } from '@/components/states/NotFoundState'

export const Route = createRootRoute({
  component: RootComponent,
  errorComponent: RootErrorComponent,
  notFoundComponent: NotFoundState,
})

function RootComponent() {
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  )
}

function RootErrorComponent() {
  const router = useRouter()

  return (
    <AppShell>
      <ErrorState onRetry={() => void router.invalidate()} />
    </AppShell>
  )
}

function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col bg-background text-foreground">
      <Nav />
      <main className="flex-1 flex flex-col">{children}</main>
      <Footer />
      <TanStackRouterDevtools position="bottom-right" />
    </div>
  )
}
