import { Link } from '@tanstack/react-router'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { CodePreviewCard } from './CodePreviewCard'

export function Hero() {
  return (
    <section className="mx-auto max-w-5xl px-6 py-24 text-center sm:px-10">
      <div className="flex flex-col items-center gap-8">
        <Badge variant="outline">
          Codebase orientation interviews, made practiceable
        </Badge>
        <div className="space-y-4">
          <h1 className="text-5xl font-bold tracking-tight text-balance sm:text-6xl">
            Practice the interviews that actually look like your job
          </h1>
          <p className="mx-auto max-w-lg text-lg leading-8 text-muted-foreground">
            Read a real codebase, fix what's broken, and ship what's missing.
            Not another algorithm quiz.
          </p>
        </div>
        <div className="flex items-center gap-3">
          <Link to="/sign-up/$" params={{ _splat: '' }}>
            <Button size="lg">Get started</Button>
          </Link>
        </div>
        <CodePreviewCard />
      </div>
    </section>
  )
}
