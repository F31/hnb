// @vitest-environment jsdom
import { describe, it, expect, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import SloDashboard from '../SloDashboard.vue'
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
  return mount(SloDashboard, { global: { plugins: [i18n] } })
}

describe('SLO dashboard', () => {
  it('renders Unknown instead of inventing evidence when the backend is unavailable', async () => {
    setDashboardApiClient({ get: vi.fn().mockResolvedValue({ data: {
      schemaVersion: 'hnb.slo/v1', generatedAt: '2026-11-24T00:00:00Z',
      operations: { status: 'Unknown', active: 0, stalled: 0, threshold: '30m', source: 'operations', rollingErrorBudgetPercent: 75.5, rollingSamples: 3, rollingWindowDays: 30 },
      capacity: { status: 'Unknown', targets: 0, knownCapacity: 0, notReported: 0, source: 'storage' },
      certificates: { status: 'Unknown', source: 'prometheus' },
    } }) } as unknown as ApiClient)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('SLO 仪表盘')
    expect(wrapper.text()).toContain('Unknown')
    expect(wrapper.text()).toContain('错误预算（30 天）')
    expect(wrapper.text()).toContain('75.5%')
  })

  it('shows the API error without fabricating health', async () => {
    setDashboardApiClient({ get: vi.fn().mockRejectedValue(new Error('monitoring unavailable')) } as unknown as ApiClient)
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.text()).toContain('monitoring unavailable')
    expect(wrapper.find('.slo-grid').exists()).toBe(false)
  })
})
