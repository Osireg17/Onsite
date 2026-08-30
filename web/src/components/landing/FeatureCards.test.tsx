import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { FeatureCards } from './FeatureCards'

describe('FeatureCards', () => {
  it('renders all three feature card titles', () => {
    render(<FeatureCards />)
    expect(
      screen.getAllByText('Real multi-file codebases')[0],
    ).toBeInTheDocument()
    expect(
      screen.getAllByText('Tests included, nothing hidden')[0],
    ).toBeInTheDocument()
    expect(
      screen.getAllByText('New problems every week')[0],
    ).toBeInTheDocument()
  })

  it('renders all three feature card descriptions', () => {
    render(<FeatureCards />)
    expect(
      screen.getAllByText(/Navigate modules, imports/)[0],
    ).toBeInTheDocument()
    expect(screen.getAllByText(/visible test suite/)[0]).toBeInTheDocument()
    expect(
      screen.getAllByText(/Fresh scenarios across new domains/)[0],
    ).toBeInTheDocument()
  })
})
