import { Circle } from 'lucide-react'
import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { StateDisplay } from './StateDisplay'

describe('StateDisplay', () => {
  it('renders its semantic content and actions', () => {
    render(
      <StateDisplay
        icon={Circle}
        label="Status"
        title="A state title"
        description="A useful description"
        actions={<button type="button">Take action</button>}
      />,
    )

    expect(
      screen.getByRole('heading', { name: 'A state title' }),
    ).toBeInTheDocument()
    expect(screen.getByText('Status')).toBeInTheDocument()
    expect(screen.getByText('A useful description')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Take action' }),
    ).toBeInTheDocument()
  })

  it('marks the icon as decorative and supports omitted optional content', () => {
    const { container } = render(
      <StateDisplay
        icon={Circle}
        title="A state title"
        description="A useful description"
      />,
    )

    expect(container.querySelector('svg')).toHaveAttribute(
      'aria-hidden',
      'true',
    )
    expect(screen.queryByText('Status')).not.toBeInTheDocument()
    expect(screen.queryByRole('button')).not.toBeInTheDocument()
  })
})
