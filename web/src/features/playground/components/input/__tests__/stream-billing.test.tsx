import { render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'

import { DEFAULT_CONFIG, DEFAULT_PARAMETER_ENABLED } from '../../../constants'
import { PlaygroundInput } from '../playground-input'

it('shows the billing effect of stopping a streamed response before submission', () => {
  const props = {
    groups: [],
    groupValue: '',
    models: [],
    modelValue: '',
    parameterEnabled: DEFAULT_PARAMETER_ENABLED,
    onModelChange: vi.fn(),
    onGroupChange: vi.fn(),
    onParameterEnabledChange: vi.fn(),
    onConfigChange: vi.fn(),
    onSubmit: vi.fn(),
  }
  const notice = 'Stopping output does not stop generation or billing'
  const page = render(
    <PlaygroundInput {...props} config={{ ...DEFAULT_CONFIG, stream: true }} />
  )
  expect(screen.getByText(notice)).toBeVisible()
  page.rerender(
    <PlaygroundInput {...props} config={{ ...DEFAULT_CONFIG, stream: false }} />
  )
  expect(screen.queryByText(notice)).toBeNull()
})
