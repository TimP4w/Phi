import { KubeResource } from "../../../core/fluxTree/models/tree";
import AppLogo from "../resource-icon/ResourceIcon";
import StatusChip from "../status-chip/StatusChip";
import { Link } from "react-router-dom";
import { ROUTES } from "../../routes/routes.enum";
import { failingCondition, statusDotClass } from "../../shared/helpers";

type ResourceRowProps = {
  resource: KubeResource;
  className?: string;
};

const ResourceRow: React.FC<ResourceRowProps> = ({ resource, className = "" }) => {
  const failureMessage = failingCondition(resource)?.message;

  return (
    <Link
      to={`${ROUTES.RESOURCE}/${resource.uid}`}
      className={`flex items-center gap-2.5 px-3 py-2 rounded-lg hover:bg-surface-secondary transition-colors text-foreground ${className}`}
    >
      <div className={`w-2 h-2 rounded-full flex-shrink-0 ${statusDotClass(resource.status)}`} />
      <div className="flex-shrink-0">
        <AppLogo groupKind={resource.groupKind} />
      </div>
      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-2 min-w-0">
          <span className="text-sm font-medium truncate">{resource.name}</span>
          <span className="text-xs text-muted flex-shrink-0">{resource.kind}</span>
          {resource.namespace && (
            <span className="text-xs text-foreground font-mono flex-shrink-0">
              {resource.namespace}
            </span>
          )}
        </div>
        {failureMessage && (
          <p className="text-xs text-danger truncate leading-tight mt-0.5">
            {failureMessage}
          </p>
        )}
      </div>
      <div className="flex-shrink-0">
        <StatusChip resource={resource} />
      </div>
    </Link>
  );
};

export default ResourceRow;
