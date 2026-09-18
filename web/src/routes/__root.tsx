import {
  createRootRoute,
  Outlet,
  useRouter,
  useRouterState,
} from '@tanstack/react-router'
import { TanStackRouterDevtools } from '@tanstack/react-router-devtools'
import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Nav } from '@/components/landing/Nav'
import { Footer } from '@/components/landing/Footer'
import { ErrorState } from '@/components/states/ErrorState'
import { NotFoundState } from '@/components/states/NotFoundState'
import { Toaster } from '@/components/ui/toast'

declare module '@tanstack/react-router' {
  interface StaticDataRouteOption {
    /**
     * Locks the shell to the viewport: no document scroll, no marketing footer.
     * Set by routes that own the full screen and scroll internally instead —
     * the problem workspace, whose editor and problem panes each scroll on
     * their own and therefore need a definite height to size against.
     */
    fullBleed?: boolean
  }
}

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
  // `min-h-svh` lets the document grow, which is right for scrolling pages but
  // leaves full-height children with no definite height to resolve against.
  const fullBleed = useRouterState({
    select: (state) =>
      state.matches.some((match) => match.staticData.fullBleed === true),
  })

  return (
    <div
      className={cn(
        'flex flex-col bg-background text-foreground',
        fullBleed ? 'h-svh overflow-hidden' : 'min-h-svh',
      )}
    >
      <Nav />
      <main className={cn('flex flex-1 flex-col', fullBleed && 'min-h-0')}>
        {children}
      </main>
      {!fullBleed && <Footer />}
      <Toaster />
      <TanStackRouterDevtools position="bottom-right" />
    </div>
  )
}
