import { describe, it, expect } from 'vitest'
import {
  certificateHealth,
  claimHealth,
  countWorkloads,
  fluxVersionOf,
  longhornHealth,
  podHealth,
  serviceEndpoints,
} from './clusterHealth'
import { LonghornNode, LonghornVolume, PersistentVolumeClaim, Pod } from './models/tree'
import { kubeResource, kustomization, makeDto, withChildren } from '../../test/fixtures'
import { TreeNodeDto } from "./models/dtos/treeDto";

const NOW = Date.parse('2026-06-01T00:00:00Z')
const DAY = 24 * 3600 * 1000

describe('countWorkloads', () => {
  it('skips excluded kinds but counts their children', () => {
    const root = withChildren(kustomization({ status: 'failed' }), [
      kubeResource({ status: 'success' }),
      kubeResource({ status: 'pending' }),
      kubeResource({ status: 'warning' }),
    ])
    expect(countWorkloads(root, new Set(['Kustomization']))).toEqual({ total: 3, unhealthy: 1 })
    expect(countWorkloads(undefined, new Set())).toEqual({ total: 0, unhealthy: 0 })
  })
})

describe('podHealth', () => {
  it('leaves completed pods out and separates pending from unhealthy', () => {
    const pod = (status: TreeNodeDto["status"], phase = 'Running') =>
      new Pod(makeDto({ kind: 'Pod', status, podMetadata: { phase } as never }))
    const health = podHealth([
      pod('success'),
      pod('pending'),
      pod('failed'),
      pod('success', 'Succeeded'),
    ])
    expect(health).toMatchObject({ ready: 1, pending: 1, unhealthy: 1 })
    expect(health.expected).toHaveLength(3)
  })
})

describe('certificateHealth', () => {
  const cert = (ready: boolean, days?: number) =>
    kubeResource({
      kind: 'Certificate',
      certificateMetadata: {
        ready,
        notAfter: days === undefined ? undefined : new Date(NOW + days * DAY).toISOString(),
      } as never,
    })

  it('does not report a certificate that is still being issued as expired', () => {
    expect(certificateHealth([cert(false), cert(false, 60)], NOW)).toEqual({
      ready: 0,
      notReady: 2,
      expiringSoon: 0,
      expired: 0,
    })
  })

  it('separates expired, expiring and healthy certificates', () => {
    expect(certificateHealth([cert(false, -1), cert(true, 5), cert(true, 60)], NOW)).toEqual({
      ready: 2,
      notReady: 0,
      expiringSoon: 1,
      expired: 1,
    })
  })
})

describe('serviceEndpoints', () => {
  it('flags tracked services without a ready endpoint, per namespace', () => {
    const service = (namespace: string, name: string) =>
      kubeResource({ kind: 'Service', namespace, name })
    const slice = (namespace: string, serviceName: string, ready: boolean) =>
      kubeResource({
        kind: 'EndpointSlice',
        namespace,
        endpointSliceMetadata: { serviceName, endpoints: [{ ready }] } as never,
      })
    const { tracked, broken } = serviceEndpoints(
      [service('a', 'web'), service('b', 'web'), service('a', 'external')],
      [slice('a', 'web', false), slice('a', 'web', true), slice('b', 'web', false)],
    )
    expect(tracked).toHaveLength(2)
    expect(broken.map((s) => s.namespace)).toEqual(['b'])
  })
})

describe('storage', () => {
  it('totals Longhorn volumes and nodes', () => {
    const volume = (robustness: string) =>
      new LonghornVolume(makeDto({ longhornVolumeMetadata: { robustness } as never }))
    const node = new LonghornNode(
      makeDto({
        longhornNodeMetadata: {
          storageUsed: 4,
          storageSchedulable: 6,
          storageMaximum: 10,
        } as never,
      }),
    )
    expect(
      longhornHealth([volume('faulted'), volume('degraded'), volume('healthy')], [node, node]),
    ).toEqual({ faulted: 1, degraded: 1, used: 8, schedulable: 12, total: 20 })
  })

  it('counts claims that are not bound', () => {
    const claim = (phase: string) =>
      new PersistentVolumeClaim(makeDto({ pvcMetadata: { phase } as never }))
    expect(claimHealth([claim('Bound'), claim('Pending')])).toEqual({ bound: 1, unbound: 1 })
  })
})

describe('fluxVersionOf', () => {
  it('returns the most common version, or null without any', () => {
    const controller = (version?: string) =>
      kubeResource({ labels: version ? { 'app.kubernetes.io/version': version } : {} })
    expect(fluxVersionOf([controller('v1'), controller('v2'), controller('v2')])).toBe('v2')
    expect(fluxVersionOf([controller()])).toBeNull()
  })
})
