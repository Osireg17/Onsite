import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import App from './App'

describe('App', () => {
  it('renders the Onsite smoke screen', () => {
    render(<App />)

    expect(
      screen.getByRole('heading', {
        name: 'Practice the interviews that actually look like your job',
      }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Browse problems' }),
    ).toBeInTheDocument()
  })
})
