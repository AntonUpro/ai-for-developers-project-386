import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it, vi } from 'vitest'
import App from './App.vue'
import { routes } from './router'

vi.mock('./api', () => ({
  createBooking: vi.fn(),
  createEventType: vi.fn(),
  listBookings: vi.fn(() => Promise.resolve({ data: [] })),
  listEventTypes: vi.fn(() => Promise.resolve({ data: [] })),
  listSlots: vi.fn(() => Promise.resolve({ data: [] })),
}))

async function mountAt(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes,
  })

  await router.push(path)
  await router.isReady()

  const wrapper = mount(App, {
    global: {
      plugins: [router],
    },
  })

  return { router, wrapper }
}

describe('App', () => {
  it('показывает главную страницу без технического статуса API', async () => {
    const { wrapper } = await mountAt('/')

    expect(wrapper.get('h1').text()).toBe('Calendar')
    expect(wrapper.text()).toContain('Быстрая запись на звонок')
    expect(wrapper.text()).toContain('Выберите свободный слот и создайте бронирование без лишних шагов.')
    expect(wrapper.text()).toContain('Как работает сервис')
    expect(wrapper.text()).toContain('окне записи на 14 дней')
    expect(wrapper.get('a[href="/event-types"]').text()).toBe('Типы событий')
    expect(wrapper.get('a[href="/bookings"]').text()).toBe('Предстоящие бронирования')
    expect(wrapper.find('[data-testid="api-status"]').exists()).toBe(false)
  })

  it('переходит на страницу записи по основному действию', async () => {
    const { router, wrapper } = await mountAt('/')

    await wrapper.get('main a[href="/book"]').trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe('/book')
    expect(wrapper.get('h1').text()).toBe('Запись на звонок')
  })

  it('переходит к предстоящим бронированиям через навигацию', async () => {
    const { router, wrapper } = await mountAt('/')

    await wrapper.get('a[href="/bookings"]').trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe('/bookings')
    expect(wrapper.get('h1').text()).toBe('Предстоящие бронирования')
  })

  it('открывает страницу записи по прямому URL', async () => {
    const { wrapper } = await mountAt('/book')

    expect(wrapper.get('h1').text()).toBe('Запись на звонок')
    expect(wrapper.text()).toContain('Выберите Тип события, дату и Слот. Время указано московское')
  })

  it('открывает предстоящие бронирования по прямому URL', async () => {
    const { wrapper } = await mountAt('/bookings')
    await flushPromises()

    expect(wrapper.get('h1').text()).toBe('Предстоящие бронирования')
    expect(wrapper.text()).toContain('Московское время (Europe/Moscow)')
    expect(wrapper.text()).toContain('Предстоящих бронирований нет')
  })
})
