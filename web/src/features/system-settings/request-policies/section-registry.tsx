import { createSectionRegistry } from '../utils/section-registry'
import { ChannelHealthSection } from './channel-health-section'
import type { RequestPolicySettings } from './defaults'
import { RoutingPolicySection } from './routing-section'
/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import {
  POLICY_SECTION_META,
  POLICY_DEFAULT_SECTION,
  type PolicySectionId,
} from './section-metadata'

const POLICY_SECTIONS = [
  {
    ...POLICY_SECTION_META.routing,
    build: () => <RoutingPolicySection />,
  },
  {
    ...POLICY_SECTION_META.health,
    build: (settings: RequestPolicySettings) => (
      <ChannelHealthSection defaultValues={settings} />
    ),
  },
] as const

const registry = createSectionRegistry<PolicySectionId, RequestPolicySettings>({
  sections: POLICY_SECTIONS,
  defaultSection: POLICY_DEFAULT_SECTION,
  basePath: '/system-settings/request-policies',
  urlStyle: 'path',
})
export const getPolicySectionContent = registry.getSectionContent
export const getPolicySectionMeta = registry.getSectionMeta

export {
  POLICY_SECTION_IDS,
  POLICY_DEFAULT_SECTION,
  type PolicySectionId,
} from './section-metadata'
export { getPolicySectionNavItems } from './section-metadata'
