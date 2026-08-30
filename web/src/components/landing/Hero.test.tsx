import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { renderWithRouter } from '@/test-utils'
import { Hero } from './Hero'

describe('Hero', () => {
  it('renders the main heading', async () => {
    await renderWithRouter(<Hero />)
    expect(screen.getAllByRole('heading')[0]).toHaveTextContent(
      'Practice the interviews that actually look like your job',
    )
  })

  it('renders the eyebrow badge', async () => {
    await renderWithRouter(<Hero />)
    expect(
      screen.getAllByText(
        'Codebase orientation interviews, made practiceable',
      )[0],
    ).toBeInTheDocument()
  })

  it('renders the subheading', async () => {
    await renderWithRouter(<Hero />)
    expect(
      screen.getAllByText(/Read a real codebase, fix what's broken/)[0],
    ).toBeInTheDocument()
  })

  it('renders the Get started CTA', async () => {
    await renderWithRouter(<Hero />)
    expect(
      screen.getAllByRole('button', { name: 'Get started' })[0],
    ).toBeInTheDocument()
  })
})
