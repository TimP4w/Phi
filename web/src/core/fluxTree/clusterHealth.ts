import { FLUX_VERSION_LABEL } from './constants/resources.const'
import { healthOf, isUnhealthy } from './models/health'
import {
  KubeResource,
  LonghornNode,
  LonghornVolume,
  PersistentVolumeClaim,
  Pod,
  walkSubtree,
} from './models/tree'

export const CERT_EXPIRY_WARNING_DAYS = 14
const CERT_EXPIRY_WARNING_MS = CERT_EXPIRY_WARNING_DAYS * 24 * 3600 * 1000

const sum = (xs: number[]): number => xs.reduce((a, b) => a + b, 0)

export function countWorkloads(
  root: KubeResource | undefined,
  excludeKinds: Set<string>,
): { total: number; unhealthy: number } {
  const counts = { total: 0, unhealthy: 0 }
  if (!root) return counts
  walkSubtree(root, (node) => {
    // Excluded kinds don't count, but their children are still walked.
    if (excludeKinds.has(node.kind)) return
    counts.total++
    if (isUnhealthy(node.status)) counts.unhealthy++
  })
  return counts
}

/** Pod readiness; pods that ran to completion are not expected to be ready. */
export function podHealth(pods: Pod[]) {
  const expected = pods.filter(
    (p) => p.metadata?.phase !== 'Succeeded' && p.metadata?.phase !== 'Completed',
  )
  const ready = expected.filter((p) => healthOf(p.status) === 'ready').length
  const unhealthy = expected.filter((p) => isUnhealthy(p.status)).length
  return { expected, ready, unhealthy, pending: expected.length - ready - unhealthy }
}

/** cert-manager certificate health; each certificate that isn't fine is counted once. */
export function certificateHealth(certs: KubeResource[], now = Date.now()) {
  const counts = { ready: 0, notReady: 0, expiringSoon: 0, expired: 0 }
  for (const { certificateMetadata: meta } of certs) {
    const expiresIn = (meta?.notAfter ? Date.parse(meta.notAfter) : NaN) - now
    if (meta?.ready) counts.ready++
    if (expiresIn < 0) counts.expired++
    else if (!meta?.ready) counts.notReady++
    else if (expiresIn < CERT_EXPIRY_WARNING_MS) counts.expiringSoon++
  }
  return counts
}

/** Services with EndpointSlices, and those among them without a single ready endpoint. */
export function serviceEndpoints(services: KubeResource[], endpointSlices: KubeResource[]) {
  const key = (namespace: string | undefined, name: string) => `${namespace ?? ''}/${name}`
  const readyByService = new Map<string, boolean>()
  for (const slice of endpointSlices) {
    const meta = slice.endpointSliceMetadata
    if (!meta?.serviceName) continue
    const k = key(slice.namespace, meta.serviceName)
    const ready = (meta.endpoints ?? []).some((e) => e.ready)
    readyByService.set(k, (readyByService.get(k) ?? false) || ready)
  }
  const tracked = services.filter((s) => readyByService.has(key(s.namespace, s.name)))
  const broken = tracked.filter((s) => !readyByService.get(key(s.namespace, s.name)))
  return { tracked, broken }
}

export function longhornHealth(volumes: LonghornVolume[], nodes: LonghornNode[]) {
  const withRobustness = (robustness: string) =>
    volumes.filter((v) => v.metadata?.robustness === robustness).length
  return {
    faulted: withRobustness('faulted'),
    degraded: withRobustness('degraded'),
    used: sum(nodes.map((n) => n.metadata?.storageUsed ?? 0)),
    schedulable: sum(nodes.map((n) => n.metadata?.storageSchedulable ?? 0)),
    total: sum(nodes.map((n) => n.metadata?.storageMaximum ?? 0)),
  }
}

export function claimHealth(pvcs: PersistentVolumeClaim[]) {
  const bound = pvcs.filter((p) => p.metadata?.phase === 'Bound').length
  return { bound, unbound: pvcs.length - bound }
}

/** Most common version label across the Flux controller deployments. */
export function fluxVersionOf(deployments: KubeResource[]): string | null {
  const counts = new Map<string, number>()
  for (const d of deployments) {
    const version = d.labels.get(FLUX_VERSION_LABEL)
    if (version) counts.set(version, (counts.get(version) ?? 0) + 1)
  }
  return [...counts].sort((a, b) => b[1] - a[1])[0]?.[0] ?? null
}
