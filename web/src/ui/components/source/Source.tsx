import {
  HelmRelease,
  Kustomization,
  isRepository,
  KubeResource as FluxResource,
} from "../../../core/fluxTree/models/tree";
import { useInjection } from "inversify-react";
import { FluxTreeStore } from "../../../core/fluxTree/stores/fluxTree.store";
import { RESOURCE_TYPE } from "../../../core/fluxTree/constants/resources.const";
import { GitCommitHorizontal } from "lucide-react";
import { Link } from "@heroui/react";
import { gitCommitUrl } from "../../shared/format";

type SourceProps = {
  fluxResource: FluxResource;
};

const Source: React.FC<SourceProps> = ({ fluxResource: node }: SourceProps) => {
  const fluxTreeStore = useInjection(FluxTreeStore);

  if (node.kind === RESOURCE_TYPE.KUSTOMIZATION) {
    const kustomization = node as Kustomization;

    if (!kustomization) {
      return;
    }

    const metadata = kustomization.metadata;
    if (!metadata) {
      return;
    }
    const source = fluxTreeStore.findRepositoryByRef(
      metadata.sourceRef,
      node.namespace,
    );
    if (!source || !isRepository(source)) {
      return;
    }

    const sourceUrl = source.getURL();
    const hash = kustomization.getLastAttemptedHash();
    const label = (
      <>
        <GitCommitHorizontal />
        {" " + hash.slice(0, 8)}
        {source.getCode()}
      </>
    );
    const className = "flex items-center gap-2 font-mono text-xs text-white";

    const commitUrl = sourceUrl && hash ? gitCommitUrl(sourceUrl, hash) : undefined;
    if (!commitUrl) {
      return <span className={className}>{label}</span>;
    }

    return (
      <Link
        href={commitUrl}
        className={`${className} hover:underline`}
        target="_blank"
        rel="noreferrer"
      >
        {label}
      </Link>
    );
  }

  if (node.kind === "HelmRelease") {
    const helmRelease = node as HelmRelease;
    const metadata = helmRelease.metadata;

    return <span className="font-mono text-xs">{metadata?.chartVersion}</span>;
  }

  return null;
};

export default Source;
