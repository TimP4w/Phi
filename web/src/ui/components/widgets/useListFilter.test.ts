import { describe, it, expect } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import { useListFilter } from './useListFilter'

describe('useListFilter', () => {
  it('seeds on open and ignores seed changes until it is reopened', () => {
    const { result, rerender } = renderHook(({ open, seed }) => useListFilter(open, seed), {
      initialProps: { open: false, seed: ['pending'] },
    })
    rerender({ open: true, seed: ['failed'] })
    expect([...result.current.active]).toEqual(['failed'])

    act(() => result.current.setQuery('web'))
    rerender({ open: true, seed: ['warning'] })
    expect(result.current.query).toBe('web')
    expect([...result.current.active]).toEqual(['failed'])

    rerender({ open: false, seed: ['warning'] })
    rerender({ open: true, seed: ['warning'] })
    expect(result.current.query).toBe('')
    expect([...result.current.active]).toEqual(['warning'])
  })
})
