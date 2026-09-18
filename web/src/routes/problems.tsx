import { createFileRoute, Outlet } from '@tanstack/react-router'
import { RedirectToSignIn, Show } from '@clerk/react'

export const Route = createFileRoute('/problems')({
  component: ProblemsLayout,
})

function ProblemsLayout() {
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
