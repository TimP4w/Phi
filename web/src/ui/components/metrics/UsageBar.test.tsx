import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import UsageBar from './UsageBar'

describe('UsageBar', () => {
  it('shows the label and the percentage', () => {
    render(<UsageBar label="CPU" percent={42} />)
    expect(screen.getByText('CPU')).toBeInTheDocument()
    expect(screen.getByRole('progressbar')).toHaveAttribute('aria-valuenow', '42')
  })
})
