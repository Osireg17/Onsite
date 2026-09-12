import { Inbox } from 'lucide-react'
import type { ReactNode } from 'react'
import { StateDisplay } from './StateDisplay'

type EmptyStateProps = {
  title: string
  description: string
  action?: ReactNode
}

export function EmptyState({ title, description, action }: EmptyStateProps) {
  return (
    <StateDisplay
      icon={Inbox}
      title={title}
      description={description}
      actions={action}
    />
  )
}
