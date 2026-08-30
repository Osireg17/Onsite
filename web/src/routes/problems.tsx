import { createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/problems')({
  component: ProblemsComponent,
})

function ProblemsComponent() {
  return <div className="p-8">Problems — coming soon</div>
}
