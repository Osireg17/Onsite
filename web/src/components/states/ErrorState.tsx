import { House, RefreshCw, TriangleAlert } from 'lucide-react'
import { Link } from '@tanstack/react-router'
import { Button, buttonVariants } from '@/components/ui/button'
import { StateDisplay } from './StateDisplay'

type ErrorStateProps = {
  onRetry: () => void
}

export function ErrorState({ onRetry }: ErrorStateProps) {
  return (
    <StateDisplay
      icon={TriangleAlert}
      title="Something went wrong"
      description="We couldn't load this page. Please try again."
      actions={
        <>
          <Button type="button" onClick={onRetry}>
            <RefreshCw aria-hidden="true" />
            Try again
          </Button>
          <Link to="/" className={buttonVariants({ variant: 'outline' })}>
            <House aria-hidden="true" />
            Go home
          </Link>
        </>
      }
    />
  )
}
