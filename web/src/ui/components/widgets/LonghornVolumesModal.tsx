import { useEffect, useRef, useState } from 'react'
import { observer } from 'mobx-react-lite'
import { useNavigate } from 'react-router-dom'
import { Chip } from '@heroui/react'
import { ExternalLink } from 'lucide-react'
import { LonghornVolume } from '../../../core/fluxTree/models/tree'
import { robustnessColor } from '../../../core/fluxTree/constants/resources.const'
import { formatBytes } from '../../shared/format'
import { ROUTES } from '../../routes/routes.enum'
import FilterListModal from './FilterListModal'
import { useListFilter } from './useListFilter'

const ROBUSTNESS = ['healthy', 'degraded', 'faulted'] as const
type Robustness = (typeof ROBUSTNESS)[number]

type Props = {
  isOpen: boolean
  onOpenChange: (isOpen: boolean) => void
  volumes: LonghornVolume[]
  initialFilter?: Robustness
}

const ROBUSTNESS_ORDER: Record<string, number> = { faulted: 0, degraded: 1, healthy: 2 }
const ROW_HEIGHT = 60

const LonghornVolumesModal: React.FC<Props> = observer(
  ({ isOpen, onOpenChange, volumes, initialFilter }) => {
    const navigate = useNavigate()
    const filter = useListFilter(isOpen, initialFilter ? [initialFilter] : [])

    const volumesRef = useRef(volumes)
    volumesRef.current = volumes
    const [frozenVolumes, setFrozenVolumes] = useState<LonghornVolume[]>([])
    useEffect(() => {
      if (isOpen) setFrozenVolumes(volumesRef.current)
    }, [isOpen])

    const robustnessOf = (v: LonghornVolume) => v.metadata?.robustness ?? ''
    const items = frozenVolumes
      .filter((v) => filter.matches(robustnessOf(v), [v.name, v.namespace]))
      .sort(
        (a, b) =>
          (ROBUSTNESS_ORDER[robustnessOf(a)] ?? 9) - (ROBUSTNESS_ORDER[robustnessOf(b)] ?? 9),
      )

    const openResource = (uid: string) => {
      onOpenChange(false)
      navigate(`${ROUTES.RESOURCE}/${uid}`)
    }

    return (
      <FilterListModal
        isOpen={isOpen}
        onOpenChange={onOpenChange}
        title="Longhorn Volumes"
        filter={filter}
        placeholder="Filter volumes…"
        chips={ROBUSTNESS.map((r) => ({ key: r, label: r, color: robustnessColor(r) }))}
        chipClassName="capitalize"
        items={items}
        total={frozenVolumes.length}
        itemKey={(v) => v.uid}
        rowHeight={ROW_HEIGHT}
        emptyText="No volumes."
        renderItem={(v) => {
          const robustness = robustnessOf(v)
          return (
            <div className="flex items-start gap-3 px-4 py-2.5">
              <Chip
                size="sm"
                color={robustnessColor(robustness)}
                variant="soft"
                className="flex-shrink-0 capitalize"
              >
                {robustness || '—'}
              </Chip>
              <div className="min-w-0 flex-1">
                <button
                  type="button"
                  onClick={() => openResource(v.uid)}
                  className="inline-flex items-center gap-1 text-sm font-medium text-foreground hover:underline max-w-full"
                >
                  <span className="truncate">{v.name}</span>
                  <ExternalLink className="w-3 h-3 flex-shrink-0" />
                </button>
                <p className="text-xs text-muted truncate">
                  {[
                    v.metadata?.state,
                    v.metadata?.size != null && formatBytes(v.metadata.size),
                    v.metadata?.numberOfReplicas != null &&
                      `${v.metadata.numberOfReplicas} replicas`,
                    v.metadata?.nodeID,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
              </div>
            </div>
          )
        }}
      />
    )
  },
)

export default LonghornVolumesModal
