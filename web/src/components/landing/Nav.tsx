import { Braces, Moon } from 'lucide-react'
import { Button } from '@/components/ui/button'

export function Nav() {
  return (
    <header className="sticky top-0 z-50 border-b border-border/60 bg-background/95 backdrop-blur">
      <div className="flex items-center justify-between px-6 py-3 sm:px-10">
        <div className="flex items-center gap-2">
          <Braces className="size-5 text-primary" />
          <span className="font-semibold">Onsite</span>
        </div>
        <nav className="hidden items-center gap-6 sm:flex">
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
            How it works
          </a>
          <a
            href="#"
            className="text-sm text-muted-foreground transition-colors hover:text-foreground"
          >
            Sign in
          </a>
        </nav>
        <div className="flex items-center gap-2">
          <button
            type="button"
            className="rounded-md p-2 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            <Moon className="size-4" />
          </button>
          <Button size="sm">Start practicing</Button>
        </div>
      </div>
    </header>
  )
}
