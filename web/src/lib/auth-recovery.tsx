import { useAuth, useClerk } from '@clerk/react'
import { QueryClientProvider } from '@tanstack/react-query'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { LogIn } from 'lucide-react'
import { StateDisplay } from '@/components/states/StateDisplay'
import { buttonVariants } from '@/components/ui/button'
import { createQueryClient } from './query-client'
import { AuthRecoveryContext } from './auth-recovery-context'

function signInUrl(): string {
  const returnUrl = window.location.href
  return `/sign-in?redirect_url=${encodeURIComponent(returnUrl)}`
}

export function AuthRecoveryProvider({ children }: { children: ReactNode }) {
  const { userId } = useAuth()
  return (
    <UserQueryProvider key={userId ?? 'signed-out'}>
      {children}
    </UserQueryProvider>
  )
}

function UserQueryProvider({ children }: { children: ReactNode }) {
  const { signOut } = useClerk()
  const queryClient = useMemo(() => createQueryClient(), [])
  const recoveryStarted = useRef(false)
  const [redirectUrl, setRedirectUrl] = useState<string | null>(null)

  useEffect(() => () => queryClient.clear(), [queryClient])

  const recover = useCallback(() => {
    if (recoveryStarted.current) return
    recoveryStarted.current = true
    const url = signInUrl()
    setRedirectUrl(url)
    queryClient.clear()
    void signOut({ redirectUrl: url }).catch(() => {
      window.location.assign(url)
    })
  }, [queryClient, signOut])

  return (
    <QueryClientProvider client={queryClient}>
      <AuthRecoveryContext.Provider value={recover}>
        {redirectUrl ? (
          <StateDisplay
            icon={LogIn}
            title="Session expired"
            description="Redirecting you to sign in again. You'll return to this page afterward."
            actions={
              <a href={redirectUrl} className={buttonVariants()}>
                Sign in
              </a>
            }
          />
        ) : (
          children
        )}
      </AuthRecoveryContext.Provider>
    </QueryClientProvider>
  )
}
