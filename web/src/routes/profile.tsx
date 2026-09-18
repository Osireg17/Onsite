import { RedirectToSignIn, Show } from '@clerk/react'
import { createFileRoute, Outlet } from '@tanstack/react-router'

// === CONTEXT ===
// Purpose: Protect every profile route behind the existing Clerk auth boundary.
// Reference: src/routes/problems.tsx:4
//
// === DEPENDENCIES ===
// Show — renders the correct branch after Clerk resolves authentication.
// RedirectToSignIn — preserves the current signed-out redirect behaviour.
// Outlet — renders either the custom profile or advanced Clerk account page.

export const Route = createFileRoute('/profile')({
  component: ProfileLayout,
})

function ProfileLayout() {
  return (
    <>
      <Show when="signed-in">
        <Outlet />
      </Show>
      <Show when="signed-out">
        <RedirectToSignIn />
      </Show>
    </>
  )
}
