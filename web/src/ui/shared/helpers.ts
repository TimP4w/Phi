import {
  Condition,
  KubeResource,
  ResourceStatus,
} from "../../core/fluxTree/models/tree";
import {
  CONDITION_TYPE,
  ERROR_TYPES,
  SUCCESS_TYPES,
  FAILING_REASONS,
  WARNING_REASONS,
  SUCCESS_REASONS,
} from "../../core/fluxTree/constants/conditions.const";
import { healthOf } from "../../core/fluxTree/models/health";
import { isEnumValue } from "../../core/shared/enum.utils";

export type StatusColor = "success" | "danger" | "warning" | "default";

// Single source of truth for how a ResourceStatus is presented; every status
// helper below derives from it. dotClass/textClass are complete Tailwind class
// strings (never interpolated) so the JIT can see them.
type StatusPresentation = {
  color: StatusColor;
  text: string;
  dotClass: string;
  textClass: string;
};

const STATUS_PRESENTATION: Record<ResourceStatus, StatusPresentation> = {
  [ResourceStatus.SUCCESS]: { color: "success", text: "Ready", dotClass: "bg-success", textClass: "text-success" },
  [ResourceStatus.FAILED]: { color: "danger", text: "Not Ready", dotClass: "bg-danger", textClass: "text-danger" },
  [ResourceStatus.PENDING]: { color: "warning", text: "Reconciling", dotClass: "bg-warning", textClass: "text-warning" },
  [ResourceStatus.WARNING]: { color: "warning", text: "Degraded", dotClass: "bg-warning", textClass: "text-warning" },
  [ResourceStatus.SUSPENDED]: { color: "default", text: "Suspended", dotClass: "bg-segment", textClass: "text-muted" },
  [ResourceStatus.UNKNOWN]: { color: "default", text: "Unknown", dotClass: "bg-segment", textClass: "text-muted" },
};

const presentationFor = (status: ResourceStatus): StatusPresentation =>
  STATUS_PRESENTATION[status] ?? STATUS_PRESENTATION[ResourceStatus.UNKNOWN];

// HeroUI semantic color for a status (chips, etc.).
export const colorByStatus = (status: ResourceStatus): StatusColor => presentationFor(status).color;

// Alias kept for call sites that read more naturally as a "chip color".
export const statusChipColor = colorByStatus;

export const statusText = (status: ResourceStatus): string => presentationFor(status).text;

// Tailwind bg-* class for a status dot.
export const statusDotClass = (status: ResourceStatus): string => presentationFor(status).dotClass;

// Coarse status grouping for the dashboard filters and Applications widget;
// "Not Ready" intentionally folds in degraded resources. Presentation comes from
// STATUS_PRESENTATION via each bucket's representative status.
export type StatusBucket = {
  label: string;
  status: ResourceStatus;
  color: StatusColor;
  dotClass: string;
  textClass: string;
  matches: (status: ResourceStatus) => boolean;
};

const BUCKET_DEFINITIONS: Pick<StatusBucket, "label" | "status" | "matches">[] = [
  { label: "Ready", status: ResourceStatus.SUCCESS, matches: (s) => healthOf(s) === "ready" },
  {
    label: "Not Ready",
    status: ResourceStatus.FAILED,
    matches: (s) => healthOf(s) === "failed" || healthOf(s) === "degraded",
  },
  { label: "Reconciling", status: ResourceStatus.PENDING, matches: (s) => healthOf(s) === "progressing" },
  { label: "Suspended", status: ResourceStatus.SUSPENDED, matches: (s) => healthOf(s) === "suspended" },
];

export const STATUS_BUCKETS: StatusBucket[] = BUCKET_DEFINITIONS.map((def) => {
  const { color, dotClass, textClass } = presentationFor(def.status);
  return { ...def, color, dotClass, textClass };
});

// Semantic tone of a single resource condition, derived from its type then reason.
export const conditionTone = (condition: Condition): StatusColor => {
  const conditionType = isEnumValue(CONDITION_TYPE, condition.type)
    ? condition.type
    : undefined;
  if (conditionType && SUCCESS_TYPES.includes(conditionType)) {
    if (condition.isUnknown) return "warning";
    return condition.status ? "success" : "danger";
  }
  if (conditionType && ERROR_TYPES.includes(conditionType)) return "danger";

  if (FAILING_REASONS.includes(condition.reason)) return "danger";
  if (WARNING_REASONS.includes(condition.reason)) return "warning";
  if (SUCCESS_REASONS.includes(condition.reason)) return "success";

  return "default";
};

const TONE_DOT_CLASS: Record<StatusColor, string> = {
  success: "bg-success",
  danger: "bg-danger",
  warning: "bg-warning",
  default: "bg-segment",
};

export const conditionDotClass = (condition: Condition): string =>
  TONE_DOT_CLASS[conditionTone(condition)];

// The first failing condition of a resource that is not healthy, if any.
export const failingCondition = (
  resource: KubeResource,
): Condition | undefined => {
  const health = healthOf(resource.status);
  if (health !== "failed" && health !== "degraded") return undefined;
  const failing = resource.conditions.filter((c) => !c.status);
  // Other types can be healthy when false, e.g. MemoryPressure on a Node.
  return failing.find((c) => (SUCCESS_TYPES as string[]).includes(c.type)) ?? failing[0];
};
