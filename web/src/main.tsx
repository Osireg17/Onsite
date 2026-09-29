import { StrictMode } from 'react'
import ReactDOM from 'react-dom/client'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { ClerkProvider } from '@clerk/react'
import { shadcn } from '@clerk/ui/themes'
import { routeTree } from './routeTree.gen'
import { ThemeProvider } from './hooks/useTheme'
import { AuthRecoveryProvider } from './lib/auth-recovery'
import './index.css'

const router = createRouter({
  routeTree,
  defaultPreload: 'intent',
  scrollRestoration: true,
})

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

const clerkPublishableKey = import.meta.env.VITE_CLERK_PUBLISHABLE_KEY
if (!clerkPublishableKey) {
  throw new Error(
    'Missing VITE_CLERK_PUBLISHABLE_KEY — set it in web/.env.local',
  )
}

const rootElement = document.getElementById('root')!
if (!rootElement.innerHTML) {
  ReactDOM.createRoot(rootElement).render(
    <StrictMode>
      <ThemeProvider>
        <ClerkProvider
          publishableKey={clerkPublishableKey}
          routerPush={(to) => router.navigate({ to })}
          routerReplace={(to) => router.navigate({ to, replace: true })}
          appearance={{ theme: shadcn }}
        >
          <AuthRecoveryProvider>
            <RouterProvider router={router} />
          </AuthRecoveryProvider>
        </ClerkProvider>
      </ThemeProvider>
    </StrictMode>,
  )
}
