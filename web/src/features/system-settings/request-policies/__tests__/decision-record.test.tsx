import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'

import { PolicyDecisionRecord } from '../decision-record'

it('explains historical client delivery stops and preserves unrelated failures', () => {
  const events = [
    {
      attempt: 1,
      elapsed_ms: 8843,
      decision: {
        action: 'stop',
        reason: 'stream_not_successful',
        source: 'system',
      },
    },
    {
      attempt: 1,
      elapsed_ms: 8850,
      decision: {
        action: 'failure',
        reason: 'upstream_failure',
        source: 'upstream',
      },
    },
  ]
  const page = render(
    <PolicyDecisionRecord events={events} clientStoppedReceiving />
  )
  expect(screen.getByText('Client stopped receiving output')).toBeVisible()
  expect(screen.getByText('Upstream request failed')).toBeVisible()
  page.rerender(<PolicyDecisionRecord events={events} />)
  expect(screen.getByText('Stream did not complete successfully')).toBeVisible()
})
