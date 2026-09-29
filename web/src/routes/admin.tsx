import { Show, SignIn } from '@clerk/react'
import { createFileRoute } from '@tanstack/react-router'
import { AdminPage } from '@/components/admin/AdminPage'

// Signed-out visitors get the Clerk sign-in inline rather than a redirect, so
// signing in lands straight back here. Authorization is the server's call: a
// signed-in non-admin gets a 403 from the API and AdminPage sends them home.
export const Route = createFileRoute('/admin')({
  component: AdminRoute,
})

function AdminRoute() {
  return (
    <>
      <Show when="signed-in">
        <AdminPage />
      </Show>
      <Show when="signed-out">
        <div className="flex justify-center p-8">
          <SignIn routing="hash" fallbackRedirectUrl="/admin" />
        </div>
      </Show>
    </>
  )
}
