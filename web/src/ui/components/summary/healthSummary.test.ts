import { describe, it, expect } from 'vitest'
import { summarizeHealth } from './healthSummary'
import { kubeResource } from '../../../test/fixtures'

describe('summarizeHealth', () => {
  it('counts resources without a status, but does not treat them as a problem', () => {
    const health = summarizeHealth([
      kubeResource({ status: 'success' }),
      kubeResource({ status: 'unknown' }),
    ])
    expect(health).toMatchObject({
      unknown: 1,
      tone: 'success',
      label: '',
      worstStatuses: undefined,
    })
  })

  it('has nothing to report when everything is ready or suspended', () => {
    const health = summarizeHealth([
      kubeResource({ status: 'success' }),
      kubeResource({ status: 'suspended' }),
    ])
    expect(health).toMatchObject({ tone: 'success', label: '', worstStatuses: undefined })
  })
})
