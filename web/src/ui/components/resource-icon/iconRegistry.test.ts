import { describe, it, expect } from 'vitest'
import { lookupIcon } from './iconRegistry'

describe('lookupIcon', () => {
  it('returns an icon node for a kind registered with one', () => {
    expect(lookupIcon({ group: '', kind: 'Pod' })).toBeDefined()
  })

  it('returns undefined for a kind with no icon', () => {
    expect(lookupIcon({ kind: 'Unicorn' })).toBeUndefined()
  })
})
