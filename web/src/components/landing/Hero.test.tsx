import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Hero } from './Hero'

describe('Hero', () => {
  it('renders the main heading', () => {
    render(<Hero />)
    expect(screen.getAllByRole('heading')[0]).toHaveTextContent(
      'Practice the interviews that actually look like your job',
    )
  })

  it('renders the eyebrow badge', () => {
    render(<Hero />)
    expect(
      screen.getAllByText(
        'Codebase orientation interviews, made practiceable',
      )[0],
    ).toBeInTheDocument()
  })

  it('renders the subheading', () => {
    render(<Hero />)
    expect(
      screen.getAllByText(/Read a real codebase, fix what's broken/)[0],
    ).toBeInTheDocument()
  })

  it('renders both CTA buttons', () => {
    render(<Hero />)
    expect(
      screen.getAllByRole('button', { name: 'Browse problems' })[0],
    ).toBeInTheDocument()
    expect(
      screen.getAllByRole('button', { name: 'See it in action' })[0],
    ).toBeInTheDocument()
  })
})
