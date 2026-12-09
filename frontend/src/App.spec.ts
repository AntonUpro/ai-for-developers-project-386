import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import App from './App.vue'

vi.mock('./api', () => ({
  health: vi.fn().mockResolvedValue({ data: { status: 'ok' } }),
}))

describe('App', () => {
  it('показывает статус API после ответа /health', async () => {
    const wrapper = mount(App)

    expect(wrapper.get('[data-testid="api-status"]').text()).toBe('API: loading')

    await flushPromises()

    expect(wrapper.get('[data-testid="api-status"]').text()).toBe('API: ok')
  })
})
