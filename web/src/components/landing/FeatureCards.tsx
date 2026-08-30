import { CalendarClock, FlaskConical, Layers } from 'lucide-react'
import { Card } from '@/components/ui/card'

const features = [
  {
    icon: Layers,
    title: 'Real multi-file codebases',
    description:
      'Navigate modules, imports, and helpers the way you would on your first day at a job.',
  },
  {
    icon: FlaskConical,
    title: 'Tests included, nothing hidden',
    description:
      'Every problem ships with a visible test suite, so you always know what "done" means.',
  },
  {
    icon: CalendarClock,
    title: 'New problems every week',
    description:
      'Fresh scenarios across new domains land regularly, so practice never goes stale.',
  },
]

export function FeatureCards() {
  return (
    <section className="mx-auto max-w-5xl px-6 pb-24 sm:px-10">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
        {features.map(({ icon: Icon, title, description }) => (
          <Card key={title}>
            <div className="flex flex-col gap-4 p-6">
              <div className="inline-flex w-fit rounded-lg bg-secondary p-2.5">
                <Icon className="size-5 text-primary" />
              </div>
              <div className="space-y-1">
                <p className="font-medium">{title}</p>
                <p className="text-sm text-muted-foreground">{description}</p>
              </div>
            </div>
          </Card>
        ))}
      </div>
    </section>
  )
}
