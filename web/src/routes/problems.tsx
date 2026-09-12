import { createFileRoute } from '@tanstack/react-router'
import { SignedIn, SignedOut, RedirectToSignIn } from '@clerk/clerk-react'
import { useProblems } from '@/lib/queries/problems'

export const Route = createFileRoute('/problems')({
  component: ProblemsRoute,
})

function ProblemsRoute() {
  return (
    <>
      <SignedIn>
        <ProblemsList />
      </SignedIn>
      <SignedOut>
        <RedirectToSignIn />
      </SignedOut>
    </>
  )
}

function ProblemsList() {
  const { data, isLoading, error } = useProblems()

  if (isLoading) {
    return <div className="p-8">Loading problems…</div>
  }

  if (error) {
    return <div className="p-8">Failed to load problems. Please try again.</div>
  }

  return (
    <div className="p-8">
      <ul className="space-y-2">
        {data?.data.map((problem) => (
          <li key={problem.id} className="rounded-md border border-border p-4">
            <div className="font-medium">{problem.domain}</div>
            <div className="text-sm text-muted-foreground">
              {problem.difficulty} · {problem.task_types}
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}
