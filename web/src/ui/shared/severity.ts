import { SeverityCounts } from '../../core/trivy/trivy'
import { StatusColor } from './helpers'

export const SEVERITY_TEXT: Record<StatusColor, string> = {
  danger: 'text-danger',
  warning: 'text-warning',
  success: 'text-success',
  default: 'text-muted',
}

export const severityStats = (c: SeverityCounts) => [
  { label: 'Critical', value: c.critical, color: SEVERITY_TEXT.danger, severity: 'CRITICAL' },
  { label: 'High', value: c.high, color: SEVERITY_TEXT.danger, severity: 'HIGH' },
  { label: 'Medium', value: c.medium, color: SEVERITY_TEXT.warning, severity: 'MEDIUM' },
  { label: 'Low', value: c.low, color: SEVERITY_TEXT.default, severity: 'LOW' },
]
