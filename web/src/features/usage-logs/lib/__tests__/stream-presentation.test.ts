import { describe, expect, it } from 'vitest'

import {
  getFirstResponseTimeColor,
  getResponseTimeColor,
  isClientOnlyDisconnect,
} from '../format'

describe('stream timing colors', () => {
  it.each([7.938, 9, 10])('marks %s seconds green for both metrics', (sec) => {
    expect(getFirstResponseTimeColor(sec)).toBe('success')
    expect(getResponseTimeColor(sec, 100)).toBe('success')
  })

  it('preserves the colors for longer first-token and total durations', () => {
    expect(getFirstResponseTimeColor(10.001)).toBe('danger')
    expect(getResponseTimeColor(11, 94)).toBe('warning')
  })
})

describe('historical stream outcomes', () => {
  const disconnected = {
    status: 'error',
    end_reason: 'client_gone',
    end_error: 'context canceled',
  }
  it('identifies a downstream-only disconnect', () => {
    expect(isClientOnlyDisconnect(disconnected)).toBe(true)
  })
  it.each([
    { end_reason: 'eof' },
    { error_count: 1 },
    { errors: ['upstream format error'] },
    { response_status: 'failed' },
    { response_status: 'incomplete' },
    { end_error: 'unexpected transport error' },
  ])('keeps independent errors visible (%j)', (extra) => {
    expect(isClientOnlyDisconnect({ ...disconnected, ...extra })).toBe(false)
  })
})
