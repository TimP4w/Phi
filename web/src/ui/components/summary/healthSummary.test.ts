import { describe, it, expect } from 'vitest'
import { summarizeHealth } from './healthSummary'
import { kubeResource } from '../../../test/fixtures'

describe('summarizeHealth', () => {
  it('does not call resources of unknown health ready', () => {
    const health = summarizeHealth([
      kubeResource({ status: 'success' }),
      kubeResource({ status: 'unknown' }),
    ])
    expect(health).toMatchObject({ tone: 'warning', label: '1 unknown' })
    expect([...health.worstStatuses!]).toEqual(['unknown'])
  })

  it('has nothing to report when everything is ready or suspended', () => {
    const health = summarizeHealth([
      kubeResource({ status: 'success' }),
      kubeResource({ status: 'suspended' }),
    ])
    expect(health).toMatchObject({ tone: 'success', label: '', worstStatuses: undefined })
  })
})
