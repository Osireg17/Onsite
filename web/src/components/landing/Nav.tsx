import { Braces, Moon, Sun } from 'lucide-react'
import { Link } from '@tanstack/react-router'
import { Show, UserButton } from '@clerk/react'
import { Button } from '@/components/ui/button'
import { ReportBugDialog } from '@/components/ReportBugDialog'
import { useTheme } from '@/hooks/useTheme'

export function Nav() {
  const { theme, toggleTheme } = useTheme()
  const isDark = theme === 'dark'

  return (
    <header className="sticky top-0 z-50 border-b border-border/60 bg-background/95 backdrop-blur">
      <div className="flex items-center justify-between px-6 py-3 sm:px-10">
        <Link to="/" className="flex items-center gap-2">
          <Braces className="size-5 text-primary" />
          <span className="font-semibold">Onsite</span>
        </Link>
        <Show when="signed-out">
          <nav className="hidden items-center gap-6 sm:flex">
            <a
              href="/#how-it-works"
              className="text-sm text-muted-foreground transition-colors hover:text-foreground"
            >
              How it works
            </a>
          </nav>
        </Show>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={toggleTheme}
            aria-label={isDark ? 'Switch to light mode' : 'Switch to dark mode'}
            aria-pressed={isDark}
            className="rounded-md p-2 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
          >
            {isDark ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </button>
          <Show when="signed-out">
            <Link
              to="/sign-in/$"
              params={{ _splat: '' }}
              className="hidden text-sm text-muted-foreground transition-colors hover:text-foreground sm:block"
            >
              Sign in
            </Link>
            <Link to="/sign-up/$" params={{ _splat: '' }}>
              <Button size="sm">Start practicing</Button>
            </Link>
          </Show>
          <Show when="signed-in">
            <ReportBugDialog />
            <Link
              to="/problems"
              className="hidden text-sm text-muted-foreground transition-colors hover:text-foreground sm:block"
            >
              Problems
            </Link>
            <UserButton
              userProfileMode="navigation"
              userProfileUrl="/profile"
            />
          </Show>
        </div>
      </div>
    </header>
  )
}
