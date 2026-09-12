import { CalendarClock, FlaskConical, Layers } from 'lucide-react'

const features = [
  {
    step: '01',
    icon: Layers,
    title: 'Real multi-file codebases',
    description:
      'Navigate modules, imports, and helpers the way you would on your first day at a job.',
  },
  {
    step: '02',
    icon: FlaskConical,
    title: 'Tests included, nothing hidden',
    description:
      'Every problem ships with a visible test suite, so you always know what "done" means.',
  },
  {
    step: '03',
    icon: CalendarClock,
    title: 'New problems every week',
    description:
      'Fresh scenarios across new domains land regularly, so practice never goes stale.',
  },
]

export function FeatureCards() {
  return (
    <section id="how-it-works" className="border-t border-border bg-muted/30">
      <div className="mx-auto max-w-5xl px-6 py-24 sm:px-10">
        <div className="mb-16 text-center">
          <p className="text-xs font-semibold uppercase tracking-widest text-primary">
            How it works
          </p>
          <h2 className="mt-3 text-3xl font-bold tracking-tight sm:text-4xl">
            Practice that mirrors the real thing
          </h2>
          <p className="mx-auto mt-4 max-w-xl text-muted-foreground">
            No abstract puzzles. Every problem is pulled from real engineering
            scenarios.
          </p>
        </div>
        <div className="grid grid-cols-1 gap-10 sm:grid-cols-3">
          {features.map(({ step, icon: Icon, title, description }) => (
            <div key={title} className="flex flex-col gap-5">
              <div className="flex items-center gap-3">
                <span className="font-mono text-sm text-muted-foreground/60">
                  {step}
                </span>
                <div className="inline-flex rounded-xl bg-primary/10 p-3">
                  <Icon className="size-5 text-primary" />
                </div>
              </div>
              <div className="space-y-2">
                <p className="font-semibold tracking-tight">{title}</p>
                <p className="text-sm leading-relaxed text-muted-foreground">
                  {description}
                </p>
              </div>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}
