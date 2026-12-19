import { useMemo } from 'react'
import { observer } from 'mobx-react-lite'
import { KubeResource, ResourceStatus } from '../../../core/fluxTree/models/tree'
import ResourceRow from '../resource-row/ResourceRow'
import FilterListModal from '../widgets/FilterListModal'
import { useListFilter } from '../widgets/useListFilter'
import { statusChipColor, statusText } from '../../shared/helpers'

type Props = {
  isOpen: boolean
  onOpenChange: (isOpen: boolean) => void
  title: string
  resources: KubeResource[]
  emptyText?: string
  // When set, the list opens filtered to these statuses and exposes chips to toggle them.
  defaultStatuses?: Set<string>
}

// Statuses in surfacing order — failures lead, ready trails.
const ALL_STATUSES = [
  ResourceStatus.FAILED,
  ResourceStatus.WARNING,
  ResourceStatus.PENDING,
  ResourceStatus.UNKNOWN,
  ResourceStatus.SUSPENDED,
  ResourceStatus.SUCCESS,
] as const

const STATUS_ORDER: Record<string, number> = Object.fromEntries(ALL_STATUSES.map((s, i) => [s, i]))

const ROW_HEIGHT = 56

/** Generic, searchable list of resources rendered as ResourceRows, shared by the inspector sections. */
const ResourceListModal: React.FC<Props> = observer(
  ({ isOpen, onOpenChange, title, resources, emptyText = 'Nothing here.', defaultStatuses }) => {
    const filter = useListFilter(isOpen, defaultStatuses)

    const sorted = useMemo(
      () =>
        [...resources].sort(
          (a, b) =>
            (STATUS_ORDER[a.status] ?? 9) - (STATUS_ORDER[b.status] ?? 9) ||
            a.kind.localeCompare(b.kind) ||
            a.name.localeCompare(b.name),
        ),
      [resources],
    )
    const presentStatuses = ALL_STATUSES.filter((s) => sorted.some((r) => r.status === s))

    return (
      <FilterListModal
        isOpen={isOpen}
        onOpenChange={onOpenChange}
        title={title}
        filter={filter}
        chips={presentStatuses.map((s) => ({
          key: s,
          label: statusText(s),
          color: statusChipColor(s),
        }))}
        items={sorted.filter((r) => filter.matches(r.status, [r.name, r.kind, r.namespace]))}
        total={sorted.length}
        itemKey={(r) => r.uid}
        renderItem={(r) => <ResourceRow resource={r} className="rounded-none px-4 h-full" />}
        rowHeight={ROW_HEIGHT}
        emptyText={emptyText}
      />
    )
  },
)

export default ResourceListModal
