import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { Nav } from './Nav'

describe('Nav', () => {
  it('renders the Onsite wordmark', () => {
    render(<Nav />)
    expect(screen.getAllByText('Onsite')[0]).toBeInTheDocument()
  })

  it('renders all nav links', () => {
    render(<Nav />)
    expect(
      screen.getAllByRole('link', { name: 'Problems' })[0],
    ).toBeInTheDocument()
    expect(
      screen.getAllByRole('link', { name: 'How it works' })[0],
    ).toBeInTheDocument()
    expect(
      screen.getAllByRole('link', { name: 'Sign in' })[0],
    ).toBeInTheDocument()
  })

  it('renders the Start practicing CTA', () => {
    render(<Nav />)
    expect(
      screen.getAllByRole('button', { name: 'Start practicing' })[0],
    ).toBeInTheDocument()
  })
})
