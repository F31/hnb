// @vitest-environment jsdom
import { describe, it, expect, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import ProductionReadiness from '../ProductionReadiness.vue'
import { setDashboardApiClient } from '../../api'
import messages from '../../locales'
import type { ApiClient } from '@hnb/types'

const i18n = createI18n({
  legacy: false,
  locale: 'zh-CN',
  fallbackLocale: 'zh-CN',
  messages: { 'zh-CN': { dashboard: messages['zh-CN']! }, 'en-US': { dashboard: messages['en-US']! } },
})

function mountPage() {
  return mount(ProductionReadiness, { global: { plugins: [i18n] } })
}

const blockedVerdict = {
  schemaVersion: 'hnb.production-readiness/v1',
  productionAuthorized: false,
  reasonCodes: ['GATE_BLOCKED', 'EVIDENCE_FIXTURE_ONLY'],
  gates: [
    { id: 'HARD-001', certified: false, reasonCodes: ['EVIDENCE_FIXTURE_ONLY'] },
    { id: 'HARD-002', certified: false, reasonCodes: ['GATE_BLOCKED'] },
  ],
}

describe('production readiness view', () => {
  it('renders the fail-closed verdict and reason codes without claiming authorization', async () => {
    setDashboardApiClient({ get: vi.fn().mockResolvedValue({ data: blockedVerdict }) } as unknown as ApiClient)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('生产就绪门禁')
    expect(wrapper.text()).toContain('否')
    expect(wrapper.text()).toContain('GATE_BLOCKED')
    expect(wrapper.text()).toContain('EVIDENCE_FIXTURE_ONLY')
    expect(wrapper.text()).toContain('HARD-002')
  })

  it('shows the API error rather than inventing an authorized state', async () => {
    setDashboardApiClient({ get: vi.fn().mockRejectedValue(new Error('readiness unavailable')) } as unknown as ApiClient)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('readiness unavailable')
    expect(wrapper.find('.readiness-body').exists()).toBe(false)
  })
})
