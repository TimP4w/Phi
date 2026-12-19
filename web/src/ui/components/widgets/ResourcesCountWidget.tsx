import { observer } from 'mobx-react-lite'
import { useInjection } from 'inversify-react'

import { KubeResource, walkSubtree } from '../../../core/fluxTree/models/tree'
import { FluxTreeStore } from '../../../core/fluxTree/stores/fluxTree.store'
import { Skeleton, useOverlayState } from '@heroui/react'
import { useMemo } from 'react'
import { FLUX_KINDS, RESOURCE_TYPE } from '../../../core/fluxTree/constants/resources.const'
import HealthButton from '../summary/HealthButton'
import { summarizeHealth } from '../summary/healthSummary'
import ResourceListModal from '../summary/ResourceListModal'

type ResourceCountWidgetProps = {
  resource?: KubeResource
  skipGrandChildren?: boolean
  // Heading label, e.g. "Subresources" → "27 Subresources".
  title?: string
  // Kinds to skip when counting/listing (their children are still walked). Defaults to the Flux kinds, so "Resources" means everything non-Flux (Flux objects have their own Reconciliation section); pass an empty set to count everything.
  excludeKinds?: Set<string>
}

// Flux objects are surfaced via Reconciliation, not the resource count.
const FLUX_KIND_SET = new Set<string>(FLUX_KINDS)

const ResourceCountWidget: React.FC<ResourceCountWidgetProps> = observer(
  ({
    resource,
    skipGrandChildren = false,
    title,
    excludeKinds = FLUX_KIND_SET,
  }: ResourceCountWidgetProps) => {
    const store = useInjection(FluxTreeStore)
    const tree = store.tree
    const modal = useOverlayState()

    const resources = useMemo(() => {
      const collected: KubeResource[] = []
      if (resource) {
        walkSubtree(resource, (node, depth) => {
          // Excluded kinds (e.g. Flux objects) don't count, but their children do.
          const excluded = excludeKinds?.has(node.kind) ?? false
          if (!excluded) collected.push(node)
          // Never prune at an excluded node: walk through it to reach countable descendants.
          return (
            !excluded &&
            depth > 0 &&
            (node.kind === RESOURCE_TYPE.KUSTOMIZATION ||
              node.kind === RESOURCE_TYPE.HELM_RELEASE) &&
            skipGrandChildren
          )
        })
      }
      return collected
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [resource, tree, skipGrandChildren, excludeKinds])

    if (!resource) {
      return (
        <Skeleton className="rounded-lg">
          <div className="h-24 rounded-lg bg-segment" />
        </Skeleton>
      )
    }

    const health = summarizeHealth(resources)
    const ready = resources.length - health.unknown
    const allGood =
      health.unknown > 0 ? `${ready} ready · ${health.unknown} without status` : `${ready} ready`

    return (
      <div className="space-y-2">
        {title && (
          <p className="text-xs font-semibold text-muted uppercase tracking-widest mb-2 px-2">
            {resources.length} {title}
          </p>
        )}
        <HealthButton tone={health.tone} label={health.label || allGood} onClick={modal.open} />
        <ResourceListModal
          isOpen={modal.isOpen}
          onOpenChange={modal.setOpen}
          title="Resources"
          resources={resources}
          emptyText="No resources."
          defaultStatuses={health.worstStatuses}
        />
      </div>
    )
  },
)

export default ResourceCountWidget
