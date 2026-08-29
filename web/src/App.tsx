import { Button } from '@/components/ui/button'

function App() {
  return (
    <main className="min-h-svh bg-background text-foreground">
      <section className="mx-auto flex min-h-svh max-w-5xl flex-col justify-center px-6 py-16 sm:px-10">
        <div className="max-w-2xl space-y-8">
          <p className="text-sm font-medium tracking-[0.2em] text-muted-foreground uppercase">
            Onsite / Codebase orientation
          </p>
          <div className="space-y-4">
            <h1 className="text-4xl font-semibold tracking-tight text-balance sm:text-6xl">
              Practice reading codebases like an engineer.
            </h1>
            <p className="max-w-xl text-lg leading-8 text-muted-foreground">
              Build confidence navigating unfamiliar systems, fixing bugs, and
              shipping thoughtful changes.
            </p>
          </div>
          <Button type="button" size="lg">
            Browse problems
          </Button>
        </div>
      </section>
    </main>
  )
}

export default App
