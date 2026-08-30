import { createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/sign-in')({
  component: SignInComponent,
})

function SignInComponent() {
  return <div className="p-8">Sign in — coming soon</div>
}
