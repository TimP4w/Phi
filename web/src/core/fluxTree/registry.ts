import {
  CORE,
  APPS,
  FLUX_KUSTOMIZE,
  FLUX_HELM,
  FLUX_SOURCE,
  LONGHORN,
} from './constants/apiGroups.const'
import { RESOURCE_TYPE } from './constants/resources.const'
import { GroupKind, groupKindKey } from './models/groupKind'
import { TreeNodeDto } from './models/dtos/treeDto'
import {
  KubeResource,
  Kustomization,
  HelmRelease,
  HelmChart,
  HelmRepository,
  GitRepository,
  OCIRepository,
  Pod,
  Deployment,
  PersistentVolumeClaim,
  PersistentVolume,
  LonghornVolume,
  LonghornNode,
  Node,
} from './models/tree'

type ResourceCtor = (dto: TreeNodeDto) => KubeResource

// Keyed by GroupKind so colliding kinds (e.g. core and Longhorn Node) resolve independently.
const registry = new Map<string, ResourceCtor>()

function register(group: string, kind: string, ctor: ResourceCtor): void {
  registry.set(groupKindKey({ group, kind }), ctor)
}

register(FLUX_KUSTOMIZE, RESOURCE_TYPE.KUSTOMIZATION, (d) => new Kustomization(d))
register(FLUX_HELM, RESOURCE_TYPE.HELM_RELEASE, (d) => new HelmRelease(d))
register(FLUX_SOURCE, RESOURCE_TYPE.HELM_CHART, (d) => new HelmChart(d))
register(FLUX_SOURCE, RESOURCE_TYPE.HELM_REPOSITORY, (d) => new HelmRepository(d))
register(FLUX_SOURCE, RESOURCE_TYPE.GIT_REPOSITORY, (d) => new GitRepository(d))
register(FLUX_SOURCE, RESOURCE_TYPE.OCI_REPOSITORY, (d) => new OCIRepository(d))
register(CORE, RESOURCE_TYPE.POD, (d) => new Pod(d))
register(APPS, RESOURCE_TYPE.DEPLOYMENT, (d) => new Deployment(d))
register(CORE, RESOURCE_TYPE.PVC, (d) => new PersistentVolumeClaim(d))
register(CORE, RESOURCE_TYPE.PV, (d) => new PersistentVolume(d))
register(CORE, RESOURCE_TYPE.NODE, (d) => new Node(d))
register(LONGHORN, RESOURCE_TYPE.NODE, (d) => new LonghornNode(d))
register(LONGHORN, RESOURCE_TYPE.VOLUME, (d) => new LonghornVolume(d))

export function lookupCtor(gk: GroupKind): ResourceCtor | undefined {
  return registry.get(groupKindKey(gk))
}
