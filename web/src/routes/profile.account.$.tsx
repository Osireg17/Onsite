import { UserProfile } from '@clerk/react'
import { shadcn } from '@clerk/ui/themes'
import { createFileRoute } from '@tanstack/react-router'

// Clerk continues to own security-sensitive account operations that are
// intentionally outside the custom profile page's scope.
export const Route = createFileRoute('/profile/account/$')({
  component: AccountProfilePage,
})

function AccountProfilePage() {
  return (
    <div className="mx-auto flex w-full max-w-5xl justify-center px-4 py-8 sm:px-6 sm:py-12">
      <UserProfile
        routing="path"
        path="/profile/account"
        appearance={{ theme: shadcn }}
        fallback={
          <p className="text-sm text-muted-foreground" role="status">
            Loading account settings…
          </p>
        }
      />
    </div>
  )
}
