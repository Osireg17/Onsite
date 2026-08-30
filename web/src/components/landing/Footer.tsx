import { Braces } from 'lucide-react'
import { Badge } from '@/components/ui/badge'

export function Footer() {
  return (
    <footer className="border-t border-border">
      <div className="mx-auto flex max-w-5xl items-center justify-between px-6 py-8 sm:px-10">
        <div className="flex items-center gap-2">
          <Braces className="size-5 text-primary" />
          <span className="font-semibold">Onsite</span>
          <Badge variant="secondary">Free while in beta</Badge>
        </div>
        <nav className="flex items-center gap-6">
          <a
            href="#"
            className="text-sm text-muted-foreground transition-colors hover:text-foreground"
          >
            Problems
          </a>
          <a
            href="#"
            className="text-sm text-muted-foreground transition-colors hover:text-foreground"
          >
            About
          </a>
        </nav>
      </div>
    </footer>
  )
}
