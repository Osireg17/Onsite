import { FileQuestion, House } from 'lucide-react'
import { Link } from '@tanstack/react-router'
import { buttonVariants } from '@/components/ui/button'
import { StateDisplay } from './StateDisplay'

export function NotFoundState() {
  return (
    <StateDisplay
      icon={FileQuestion}
      label="404"
      title="Page not found"
      description="The page you're looking for doesn't exist or may have moved."
      actions={
        <Link to="/" className={buttonVariants()}>
          <House aria-hidden="true" />
          Go home
        </Link>
      }
    />
  )
}
