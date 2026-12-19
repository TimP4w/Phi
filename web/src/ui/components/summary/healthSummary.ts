import { KubeResource, ResourceStatus } from '../../../core/fluxTree/models/tree'
import { Health, healthOf } from '../../../core/fluxTree/models/health'
import { HealthTone } from './HealthButton'

/** Counts what needs attention in a set of resources, for a HealthButton and the modal it opens. */
export function summarizeHealth(resources: KubeResource[]) {
  const count = (health: Health) => resources.filter((r) => healthOf(r.status) === health).length
  const failed = count('failed')
  const degraded = count('degraded')
  const unknown = count('unknown')
  const reconciling = count('progressing')

  const tone: HealthTone =
    failed > 0 ? 'danger' : degraded + unknown + reconciling > 0 ? 'warning' : 'success'
  // Empty when nothing needs attention.
  const label = [
    failed > 0 && `${failed} failed`,
    degraded > 0 && `${degraded} degraded`,
    unknown > 0 && `${unknown} unknown`,
    reconciling > 0 && `${reconciling} reconciling`,
  ]
    .filter(Boolean)
    .join(' · ')
  const worstStatuses =
    failed > 0
      ? new Set([ResourceStatus.FAILED])
      : degraded > 0
        ? new Set([ResourceStatus.WARNING])
        : unknown > 0
          ? new Set([ResourceStatus.UNKNOWN])
          : reconciling > 0
            ? new Set([ResourceStatus.PENDING])
            : undefined

  return { failed, degraded, reconciling, tone, label, worstStatuses }
}
