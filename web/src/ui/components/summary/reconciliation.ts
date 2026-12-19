import {
  FluxResource,
  KubeResource,
  Kustomization,
  walkSubtree,
} from '../../../core/fluxTree/models/tree'
import {
  FLUX_APPLICATION_KINDS,
  FLUX_REPOSITORY_KINDS,
} from '../../../core/fluxTree/constants/resources.const'
import { HealthTone } from './HealthButton'
import { summarizeHealth } from './healthSummary'

const APP_KINDS = new Set<string>(FLUX_APPLICATION_KINDS)
const SOURCE_KINDS = new Set<string>(FLUX_REPOSITORY_KINDS)

/** Walk a subtree, summarising its Flux objects' reconcile state into a HealthButton tone + label. */
export function computeReconciliation(root: KubeResource | undefined) {
  const apps: KubeResource[] = []
  const sources: KubeResource[] = []
  if (root) {
    walkSubtree(root, (n) => {
      if (APP_KINDS.has(n.kind)) apps.push(n)
      else if (SOURCE_KINDS.has(n.kind)) sources.push(n)
    })
  }

  const health = summarizeHealth(apps)
  const suspended = apps.filter((a) => a instanceof FluxResource && a.isSuspended).length
  const drift = apps.filter((a) => a instanceof Kustomization && a.hasDrift).length
  const sourcesFailed = summarizeHealth(sources).failed

  const tone: HealthTone =
    sourcesFailed > 0 ? 'danger' : health.tone === 'success' && drift > 0 ? 'warning' : health.tone
  const sourcesLabel = `${sourcesFailed} source${sourcesFailed > 1 ? 's' : ''} failed`
  const label =
    health.failed === 0 && sourcesFailed > 0
      ? sourcesLabel
      : health.label || (drift > 0 ? `${drift} out of sync` : 'All reconciled')

  return { ...health, apps, sources, suspended, drift, sourcesFailed, tone, label }
}
