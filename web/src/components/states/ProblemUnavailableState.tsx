import { Link } from '@tanstack/react-router'
import { FileWarning } from 'lucide-react'
import { Button, buttonVariants } from '@/components/ui/button'
import { StateDisplay } from './StateDisplay'

export function ProblemUnavailableState() {
  return (
    <StateDisplay
      icon={FileWarning}
      title="Problem unavailable"
      description="This problem has no editable starter file. Choose another problem while we fix it."
      actions={
        <>
          <Button type="button" disabled variant="outline">
            Run Tests
          </Button>
          <Button type="button" disabled variant="outline">
            Submit
          </Button>
          <Link to="/problems" className={buttonVariants()}>
            Browse problems
          </Link>
        </>
      }
    />
  )
}
