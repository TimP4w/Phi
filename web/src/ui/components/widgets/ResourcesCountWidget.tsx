import { observer } from "mobx-react-lite";
import { useInjection } from "inversify-react";

import {
  KubeResource,
  ResourceStatus,
  walkSubtree,
} from "../../../core/fluxTree/models/tree";
import { FluxTreeStore } from "../../../core/fluxTree/stores/fluxTree.store";
import { Skeleton, useOverlayState } from "@heroui/react";
import { useMemo } from "react";
import {
  FLUX_KINDS,
  RESOURCE_TYPE,
} from "../../../core/fluxTree/constants/resources.const";
import HealthButton from "../summary/HealthButton";
import ResourceListModal from "../summary/ResourceListModal";

type ResourceCountWidgetProps = {
  resource?: KubeResource;
  skipGrandChildren?: boolean;
  // Heading label, e.g. "Subresources" → "27 Subresources".
  title?: string;
  // Kinds to skip when counting/listing (their children are still walked). Defaults to the Flux kinds, so "Resources" means everything non-Flux (Flux objects have their own Reconciliation section); pass an empty set to count everything.
  excludeKinds?: Set<string>;
};

// Flux objects are surfaced via Reconciliation, not the resource count.
const FLUX_KIND_SET = new Set<string>(FLUX_KINDS);

const ResourceCountWidget: React.FC<ResourceCountWidgetProps> = observer(
  ({
    resource,
    skipGrandChildren = false,
    title,
    excludeKinds = FLUX_KIND_SET,
  }: ResourceCountWidgetProps) => {
    const store = useInjection(FluxTreeStore);
    const tree = store.tree;
    const modal = useOverlayState();

    const resources = useMemo(() => {
      const collected: KubeResource[] = [];
      if (resource) {
        walkSubtree(resource, (node, depth) => {
          // Excluded kinds (e.g. Flux objects) don't count, but their children do.
          const excluded = excludeKinds?.has(node.kind) ?? false;
          if (!excluded) collected.push(node);
          // Never prune at an excluded node: walk through it to reach countable descendants.
          return (
            !excluded &&
            depth > 0 &&
            (node.kind === RESOURCE_TYPE.KUSTOMIZATION ||
              node.kind === RESOURCE_TYPE.HELM_RELEASE) &&
            skipGrandChildren
          );
        });
      }
      return collected;
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [resource, tree, skipGrandChildren, excludeKinds]);

    if (!resource) {
      return (
        <Skeleton className="rounded-lg">
          <div className="h-24 rounded-lg bg-segment" />
        </Skeleton>
      );
    }

    const failedCount = resources.filter(
      (r) => r.status === ResourceStatus.FAILED,
    ).length;
    const pendingCount = resources.filter(
      (r) =>
        r.status === ResourceStatus.PENDING ||
        r.status === ResourceStatus.WARNING,
    ).length;

    const health: "danger" | "warning" | "success" =
      failedCount > 0 ? "danger" : pendingCount > 0 ? "warning" : "success";

    const healthLabel =
      failedCount > 0
        ? `${failedCount} failed${pendingCount > 0 ? ` · ${pendingCount} reconciling` : ""}`
        : pendingCount > 0
          ? `${pendingCount} reconciling`
          : `${resources.length} ready`;

    // The modal opens pre-filtered to the worst tier present.
    const defaultStatuses =
      failedCount > 0
        ? new Set([ResourceStatus.FAILED])
        : pendingCount > 0
          ? new Set([ResourceStatus.PENDING, ResourceStatus.WARNING])
          : new Set<string>();

    return (
      <div className="space-y-2">
        {title && (
          <p className="text-xs font-semibold text-muted uppercase tracking-widest mb-2 px-2">
            {resources.length} {title}
          </p>
        )}
        <HealthButton tone={health} label={healthLabel} onClick={modal.open} />
        <ResourceListModal
          isOpen={modal.isOpen}
          onOpenChange={modal.setOpen}
          title="Resources"
          resources={resources}
          emptyText="No resources."
          defaultStatuses={defaultStatuses}
        />
      </div>
    );
  },
);

export default ResourceCountWidget;
