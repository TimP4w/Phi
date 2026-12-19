import { describe, it, expect } from 'vitest'
import { healthOf, isUnhealthy } from './health'
import { ResourceStatus } from './tree'

describe('health', () => {
  it.each([
    [ResourceStatus.SUCCESS, 'ready', false],
    [ResourceStatus.PENDING, 'progressing', false],
    [ResourceStatus.SUSPENDED, 'suspended', false],
    [ResourceStatus.WARNING, 'degraded', true],
    [ResourceStatus.FAILED, 'failed', true],
    [ResourceStatus.UNKNOWN, 'unknown', false],
  ])('classifies %s as %s', (status, health, unhealthy) => {
    expect(healthOf(status)).toBe(health)
    expect(isUnhealthy(status)).toBe(unhealthy)
  })
})
