import { ReactNode } from 'react'
import { ProgressBar } from '@heroui/react'
import { UsageColor, usageColor } from '../../shared/format'

/** Labelled 0–100 usage bar, coloured by how close it is to full. */
const UsageBar: React.FC<{
  label: ReactNode
  percent: number
  okColor?: UsageColor
  className?: string
}> = ({ label, percent, okColor, className }) => (
  <ProgressBar
    size="sm"
    aria-label="Usage"
    value={percent}
    color={usageColor(percent, okColor)}
    className={className}
  >
    <div className="flex items-center justify-between text-xs">
      <span className="flex items-center gap-1">{label}</span>
      <ProgressBar.Output />
    </div>
    <ProgressBar.Track>
      <ProgressBar.Fill />
    </ProgressBar.Track>
  </ProgressBar>
)

export default UsageBar
