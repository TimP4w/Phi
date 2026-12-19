import { Condition } from "../../../core/fluxTree/models/tree";
import { DynamicIcon, IconName } from "lucide-react/dynamic";

import {
  CONDITION_TYPE,
  ERROR_TYPES,
} from "../../../core/fluxTree/constants/conditions.const";
import { isEnumValue } from "../../../core/shared/enum.utils";
import { ICONS } from "../../shared/icons";
import { conditionTone, StatusColor } from "../../shared/helpers";
import { Chip, Tooltip } from "@heroui/react";

type ConditionTagProps = {
  condition: Condition;
  key: string;
} & React.HTMLAttributes<HTMLDivElement>;

const ICON_BY_TONE: Record<StatusColor, IconName> = {
  success: ICONS.SUCCESS,
  danger: ICONS.WARNING,
  warning: ICONS.WARNING,
  default: ICONS.INFO,
};

const isErrorType = (type: string) =>
  isEnumValue(CONDITION_TYPE, type) && ERROR_TYPES.includes(type);

function getConditionDisplay(condition: Condition): {
  icon: IconName;
  color: StatusColor;
} {
  const color = conditionTone(condition);
  const icon = isErrorType(condition.type) ? ICONS.ERROR : ICON_BY_TONE[color];
  return { icon, color };
}

const ConditionTag: React.FC<ConditionTagProps> = ({
  condition,
}: ConditionTagProps) => {
  const { icon, color } = getConditionDisplay(condition);

  return (
    <Tooltip>
      <Tooltip.Trigger>
        <Chip color={color} variant="tertiary">
          <span className="flex items-center gap-1">
            <DynamicIcon name={icon} size={16} />
            {condition.type}
          </span>
        </Chip>
      </Tooltip.Trigger>
      <Tooltip.Content>{condition.message}</Tooltip.Content>
    </Tooltip>
  );
};

export default ConditionTag;
