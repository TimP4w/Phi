import { ResourceStatus } from './tree'

export type Health = 'ready' | 'progressing' | 'degraded' | 'failed' | 'suspended' | 'unknown'

const HEALTH: Record<ResourceStatus, Health> = {
  [ResourceStatus.SUCCESS]: 'ready',
  [ResourceStatus.PENDING]: 'progressing',
  [ResourceStatus.WARNING]: 'degraded',
  [ResourceStatus.FAILED]: 'failed',
  [ResourceStatus.SUSPENDED]: 'suspended',
  [ResourceStatus.UNKNOWN]: 'unknown',
}

/** The single place that decides what a resource status means for its health. */
export const healthOf = (status: ResourceStatus): Health => HEALTH[status] ?? 'unknown'

const UNHEALTHY: Health[] = ['failed', 'degraded', 'unknown']

/** Progressing and suspended resources are not ready, but nothing is wrong with them. */
export const isUnhealthy = (status: ResourceStatus): boolean => UNHEALTHY.includes(healthOf(status))
