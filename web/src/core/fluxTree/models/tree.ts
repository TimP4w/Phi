import {
  ConditionDto,
  ContainerDto,
  DeploymentMetadataDto,
  GitRepositoryMetadataDto,
  HelmChartMetadataDto,
  HelmReleaseMetadataDto,
  HelmRepositoryMetadataDto,
  KustomizationMetadataDto,
  LogMessageDto,
  LonghornNodeMetadataDto,
  LonghornVolumeMetadataDto,
  NodeMetadataDto,
  OCIRepositoryMetadataDto,
  PersistentVolumeClaimMetadataDto,
  PersistentVolumeMetadataDto,
  PodMetadataDto,
  SourceRefDto,
  TreeNodeDto,
  ServiceMetadataDto,
  RouteMetadataDto,
  EndpointSliceMetadataDto,
  GatewayMetadataDto,
  CertificateMetadataDto,
  NetworkPolicyMetadataDto,
  ProxyMetadataDto,
  TrivyMetadataDto,
} from "./dtos/treeDto";
import {
  FLUX_NAMESPACE,
  RESOURCE_TYPE,
  FluxRole,
} from "../constants/resources.const";
import { GroupKind } from "./groupKind";
import { lookupCtor } from "../registry";

export class Tree {
  root: KubeResource;

  constructor(root: KubeResource) {
    this.root = root;
  }

  public getFluxControllersDeployments(): Deployment[] {
    const result: Deployment[] = [];
    this.root.children.forEach((child) => {
      if (
        child.kind === RESOURCE_TYPE.DEPLOYMENT &&
        child.namespace === FLUX_NAMESPACE
      ) {
        result.push(child as Deployment);
      }
    });

    return result.sort((a, b) => a.name.localeCompare(b.name));
  }

  public traverse(
    startNode: KubeResource,
    callback: (node: KubeResource, layer: number) => boolean,
  ): void {
    walkSubtree(startNode, callback);
  }
}

export function walkSubtree(
  root: KubeResource,
  visit: (node: KubeResource, depth: number) => boolean | void,
): void {
  const recur = (node: KubeResource, depth: number, visited: Set<string>) => {
    if (visited.has(node.uid)) return;
    visited.add(node.uid);
    if (visit(node, depth)) return;
    for (const child of node.children ?? []) recur(child, depth + 1, visited);
  };
  recur(root, 0, new Set());
}

export class KubeResource {
  uid: string;
  name: string;
  kind: string;
  version?: string;
  namespace?: string;
  resource?: string;
  group?: string;
  createdAt: Date;
  deletedAt?: Date;
  children: KubeResource[] = [];
  annotations: Map<string, string>;
  labels: Map<string, string>;
  parentIDs: string[];
  status: ResourceStatus;
  conditions: Condition[] = [];
  isFluxManaged: boolean = false;
  isReconcilable: boolean = false;
  // Classification facts from the backend GroupKind registry (see treeDto).
  fluxRole?: FluxRole;
  hasMetrics: boolean = false;
  // Networking metadata — present only on the relevant kinds, used by the
  // network topology view to resolve traffic edges.
  serviceMetadata?: ServiceMetadataDto;
  routeMetadata?: RouteMetadataDto;
  endpointSliceMetadata?: EndpointSliceMetadataDto;
  gatewayMetadata?: GatewayMetadataDto;
  certificateMetadata?: CertificateMetadataDto;
  networkPolicyMetadata?: NetworkPolicyMetadataDto;
  proxyMetadata?: ProxyMetadataDto;
  // Present only on Trivy Operator report resources; consumed as a findings
  // overlay rather than rendered as a tree node.
  trivyMetadata?: TrivyMetadataDto;

  constructor();
  constructor(dto: TreeNodeDto);
  constructor(dto?: TreeNodeDto) {
    if (dto) {
      this.uid = dto.uid;
      this.name = dto.name;
      this.kind = dto.kind;
      this.version = dto.version;
      this.namespace = dto.namespace;
      this.resource = dto.resource;
      this.group = dto.group;
      this.parentIDs = dto.parentIDs || [];
      this.createdAt = new Date(dto.createdAt);
      this.deletedAt = dto.deletedAt ? new Date(dto.deletedAt) : undefined;
      this.children = [];

      this.annotations = dto.annotations
        ? new Map(Object.entries(dto.annotations))
        : new Map();
      this.labels = dto.labels
        ? new Map(Object.entries(dto.labels))
        : new Map();
      this.conditions = dto.conditions
        ? dto.conditions.map((condition) => new Condition(condition))
        : [];
      this.status = dto.status
        ? stringToResourceStatus(dto.status)
        : ResourceStatus.UNKNOWN;
      this.isFluxManaged = dto.isFluxManaged;
      this.isReconcilable = dto.isReconcilable ?? false;
      this.fluxRole = dto.fluxRole;
      this.hasMetrics = dto.hasMetrics ?? false;
      this.serviceMetadata = dto.serviceMetadata;
      this.routeMetadata = dto.routeMetadata;
      this.endpointSliceMetadata = dto.endpointSliceMetadata;
      this.gatewayMetadata = dto.gatewayMetadata;
      this.certificateMetadata = dto.certificateMetadata;
      this.networkPolicyMetadata = dto.networkPolicyMetadata;
      this.proxyMetadata = dto.proxyMetadata;
      this.trivyMetadata = dto.trivyMetadata;
    } else {
      this.uid = "";
      this.name = "";
      this.kind = "";
      this.version = "";
      this.namespace = "";
      this.resource = "";
      this.group = "";
      this.labels = new Map<string, string>();
      this.annotations = new Map<string, string>();
      this.parentIDs = [];
      this.createdAt = new Date();
      this.status = ResourceStatus.UNKNOWN;
    }
  }

  get groupKind(): GroupKind {
    return { group: this.group, kind: this.kind };
  }

  static fromDto(dto: TreeNodeDto): KubeResource {
    // Subclass from the registry; unknown types fall back to base KubeResource.
    const ctor = lookupCtor({ group: dto.group, kind: dto.kind });
    return ctor ? ctor(dto) : new KubeResource(dto);
  }
}

export abstract class FluxResource extends KubeResource {
  // isReconcilable comes from the DTO (backend registry), set in the base ctor.
  lastHandledReconcileAt?: Date;
  isReconciling: boolean;
  isSuspended: boolean;
  lastSyncAt?: Date;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.lastHandledReconcileAt = dto.fluxMetadata?.lastHandledReconcileAt
      ? new Date(dto.fluxMetadata.lastHandledReconcileAt)
      : undefined;
    this.isReconciling = dto.fluxMetadata?.isReconciling || false;
    this.isSuspended = dto.fluxMetadata?.isSuspended || false;
    this.lastSyncAt = dto.fluxMetadata?.lastSyncAt
      ? new Date(dto.fluxMetadata.lastSyncAt)
      : undefined;
  }
}

export interface Repository extends FluxResource {
  getURL(): string;
  getCode(): string;
}

// HelmRepository and Bucket carry the repository flux role but expose no URL/code.
export function isRepository(resource: KubeResource): resource is Repository {
  return resource instanceof GitRepository || resource instanceof OCIRepository;
}

// TODO: don't map into metadata, but as object property directly (TBD)
export class HelmRelease extends FluxResource {
  metadata: HelmReleaseMetadataDto | null;
  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.helmReleaseMetadata ?? null;
  }
}
export class Kustomization extends FluxResource {
  metadata: KustomizationMetadataDto | null;
  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.kustomizationMetadata ?? null;
  }

  getLastAttemptedHash(): string {
    return this.metadata?.lastAttemptedRevision
      ? this.metadata?.lastAttemptedRevision.slice(
          this.metadata?.lastAttemptedRevision.indexOf(":") + 1,
        )
      : "";
  }

  get hasDrift(): boolean {
    const applied = this.metadata?.lastAppliedRevision;
    const attempted = this.metadata?.lastAttemptedRevision;
    return !!applied && !!attempted && applied !== attempted;
  }
}

export class HelmChart extends FluxResource {
  metadata: HelmChartMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.helmChartMetadata ?? null;
  }
}

export class HelmRepository extends FluxResource {
  metadata: HelmRepositoryMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.helmRepositoryMetadata ?? null;
  }
}

export class GitRepository extends FluxResource implements Repository {
  metadata: GitRepositoryMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.gitRepositoryMetadata ?? null;
  }

  getURL(): string {
    return this.metadata?.url || "";
  }

  getCode(): string {
    if (this.metadata?.branch) {
      return `@${this.metadata?.branch}`;
    }

    if (this.metadata?.tag) {
      return `:${this.metadata?.tag}`;
    }

    if (this.metadata?.semver) {
      return `:${this.metadata?.semver}`;
    }

    if (this.metadata?.commit) {
      return `:${this.metadata?.commit.slice(0, 8)}`;
    }

    if (this.metadata?.name) {
      return `:${this.metadata?.name}`;
    }

    return "";
  }
}

export class OCIRepository extends FluxResource implements Repository {
  metadata: OCIRepositoryMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.ociRepositoryMetadata ?? null;
  }

  getURL(): string {
    return this.metadata?.url || "";
  }

  getCode() {
    if (this.metadata?.digest) {
      return `@${this.metadata?.digest.slice(7)}`;
    }

    if (this.metadata?.tag) {
      return `:${this.metadata?.tag}`;
    }

    if (this.metadata?.semver) {
      return `:${this.metadata?.semver}`;
    }

    if (this.metadata?.semverFilter) {
      return `:${this.metadata?.semverFilter}`;
    }

    return "";
  }
}

export class Pod extends KubeResource {
  metadata: PodMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.podMetadata ?? null;
  }
}

export class Deployment extends KubeResource {
  metadata: DeploymentMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.deploymentMetadata ?? null;
  }
}

export class PersistentVolumeClaim extends KubeResource {
  metadata: PersistentVolumeClaimMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.pvcMetadata ?? null;
  }
}

export class PersistentVolume extends KubeResource {
  metadata: PersistentVolumeMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.pvMetadata ?? null;
  }
}

// sumRequestedStorage totals spec.resources.requests.storage (bytes) across
// every PersistentVolumeClaim in the subtree rooted at node — how much storage
// the branch (e.g. a Kustomization) asks for. Always derivable from the tree,
// independent of the Prometheus integration. pvcCount lets callers caveat a
// measured-usage figure that covers only some of the claims.
export function sumRequestedStorage(node: KubeResource): {
  requested: number;
  pvcCount: number;
} {
  let requested = 0;
  let pvcCount = 0;
  walkSubtree(node, (n) => {
    if (n instanceof PersistentVolumeClaim) {
      pvcCount++;
      requested += n.metadata?.requested ?? 0;
    }
  });
  return { requested, pvcCount };
}

export class LonghornVolume extends KubeResource {
  metadata: LonghornVolumeMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.longhornVolumeMetadata ?? null;
  }
}

export class LonghornNode extends KubeResource {
  metadata: LonghornNodeMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.longhornNodeMetadata ?? null;
  }
}

export class Node extends KubeResource {
  metadata: NodeMetadataDto | null;

  constructor(dto: TreeNodeDto) {
    super(dto);
    this.metadata = dto.nodeMetadata ?? null;
  }

  /** Ready when the Kubernetes "Ready" condition reports status "True". */
  get isReady(): boolean {
    return this.conditions.some((c) => c.type === "Ready" && c.status);
  }
}

export type Container = ContainerDto;
export type SourceRef = SourceRefDto;

export enum ResourceStatus {
  SUCCESS = "success",
  FAILED = "failed",
  PENDING = "pending",
  WARNING = "warning",
  UNKNOWN = "unknown",
  SUSPENDED = "suspended",
}

export class Condition {
  lastTransitionTime: Date;
  type: string;
  status: boolean;
  isUnknown: boolean;
  failing: boolean;
  message: string;
  reason: string;

  constructor(dto: ConditionDto) {
    this.lastTransitionTime = new Date(dto.lastTransitionTime);
    this.type = dto.type;
    this.status = dto.status === "True";
    this.isUnknown = dto.status === "Unknown";
    this.failing = dto.failing ?? dto.status !== "True";
    this.message = dto.message;
    this.reason = dto.reason;
  }
}

export class PodLog {
  private static nextId = 0;
  readonly id = PodLog.nextId++;
  log: string;
  timestamp: Date;
  container: string;

  constructor(timestamp: string, log: string, container: string) {
    this.log = log;
    this.timestamp = new Date(timestamp);
    this.container = container;
  }

  static fromDto(dto: LogMessageDto): PodLog {
    return new PodLog(dto.timestamp.toString(), dto.log, dto.container);
  }
}

function stringToResourceStatus(status: string): ResourceStatus {
  if (Object.values(ResourceStatus).includes(status as ResourceStatus)) {
    return status as ResourceStatus;
  }
  console.warn(`Unknown ResourceStatus "${status}", defaulting to UNKNOWN`);
  return ResourceStatus.UNKNOWN;
}

export type VisualizationNodeData = {
  treeNode: KubeResource;
  isRoot?: boolean;
};
