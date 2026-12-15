import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import { listBookings, type Booking, type EventType } from '../api'
import BookingsPage from './BookingsPage.vue'

vi.mock('../api', () => ({
  listBookings: vi.fn(),
}))

type ListResult = {
  data?: Booking[]
  error?: { code: string; message: string }
}

const mockedListBookings = listBookings as unknown as Mock<() => Promise<ListResult>>

function success(data: Booking[]): ListResult {
  return { data }
}

function failure(): ListResult {
  return {
    error: { code: 'INTERNAL_ERROR', message: 'Внутренняя ошибка сервера.' },
  }
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text() === text)
  if (!button) {
    throw new Error(`button "${text}" not found`)
  }
  return button
}

const consultation: EventType = {
  id: 'consultation-30',
  name: 'Консультация',
  description: 'Разберём текущую задачу.',
  durationMinutes: 30,
}

const deep: EventType = {
  id: 'deep-60',
  name: 'Глубокий разбор',
  description: null,
  durationMinutes: 60,
}

const quick: EventType = {
  id: 'quick-5',
  name: 'Быстрый созвон',
  description: null,
  durationMinutes: 5,
}

const bookingTuesday: Booking = {
  id: '22222222-2222-2222-2222-222222222222',
  eventType: quick,
  guestName: 'Мария',
  guestEmail: 'maria@example.com',
  startAt: '2026-06-16T06:00:00Z',
  endAt: '2026-06-16T06:05:00Z',
}

const bookingMondayLate: Booking = {
  id: '33333333-3333-3333-3333-333333333333',
  eventType: deep,
  guestName: 'Пётр',
  guestEmail: 'petr@example.com',
  startAt: '2026-06-15T07:00:00Z',
  endAt: '2026-06-15T08:00:00Z',
}

const bookingMondayEarly: Booking = {
  id: '11111111-2222-3333-4444-555555555555',
  eventType: consultation,
  guestName: 'Иван',
  guestEmail: 'guest@example.com',
  startAt: '2026-06-15T06:30:00Z',
  endAt: '2026-06-15T07:00:00Z',
}

const replacement: Booking = {
  id: '44444444-4444-4444-4444-444444444444',
  eventType: deep,
  guestName: 'Анна',
  guestEmail: 'anna@example.com',
  startAt: '2026-06-17T06:00:00Z',
  endAt: '2026-06-17T07:00:00Z',
}

describe('BookingsPage', () => {
  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('показывает текстовый статус и skeleton при первой загрузке', async () => {
    let resolveRequest!: (value: ListResult) => void
    mockedListBookings.mockReturnValue(
      new Promise((resolve) => {
        resolveRequest = resolve
      }),
    )

    const wrapper = mount(BookingsPage)
    await nextTick()

    expect(wrapper.get('[role="status"]').text()).toBe('Загрузка Бронирований…')
    expect(wrapper.findAll('.booking-card--skeleton')).toHaveLength(3)

    resolveRequest(success([]))
    await flushPromises()

    expect(wrapper.find('.booking-card--skeleton').exists()).toBe(false)
    expect(wrapper.text()).toContain('Предстоящих бронирований нет')
  })

  it('показывает пустое состояние и московское время', async () => {
    mockedListBookings.mockResolvedValue(success([]))

    const wrapper = mount(BookingsPage)
    await flushPromises()

    expect(wrapper.text()).toContain('Предстоящих бронирований нет')
    expect(wrapper.text()).toContain('Московское время (Europe/Moscow)')
    expect(wrapper.findAll('.booking-card')).toHaveLength(0)
  })

  it('сортирует Бронирования и группирует их по московским датам с днём недели', async () => {
    mockedListBookings.mockResolvedValue(
      success([bookingTuesday, bookingMondayLate, bookingMondayEarly]),
    )

    const wrapper = mount(BookingsPage)
    await flushPromises()

    const titles = wrapper.findAll('.bookings-group__title').map((item) => item.text())
    expect(titles).toEqual([
      '15 июня 2026, понедельник',
      '16 июня 2026, вторник',
    ])

    const cards = wrapper.findAll('.booking-card')
    expect(cards).toHaveLength(3)
    expect(cards.map((card) => card.get('h3').text())).toEqual([
      'Консультация',
      'Глубокий разбор',
      'Быстрый созвон',
    ])
  })

  it('показывает в карточке Тип события, время, длительность, имя и email как mailto', async () => {
    mockedListBookings.mockResolvedValue(success([bookingMondayEarly]))

    const wrapper = mount(BookingsPage)
    await flushPromises()

    const card = wrapper.get('.booking-card')
    expect(card.get('h3').text()).toBe('Консультация')
    expect(card.get('.booking-card__time').text()).toBe('09:30–10:00')
    expect(card.get('.booking-card__duration').text()).toBe('30 минут')
    expect(card.text()).toContain('Иван')
    expect(card.text()).toContain('guest@example.com')

    const email = card.get('a')
    expect(email.text()).toBe('guest@example.com')
    expect(email.attributes('href')).toBe('mailto:guest@example.com')

    expect(wrapper.text()).not.toContain(bookingMondayEarly.id)
    expect(wrapper.text()).not.toContain('Отменить')
    expect(wrapper.text()).not.toContain('Перенести')
  })

  it('показывает ошибку первой загрузки и повторяет запрос по кнопке', async () => {
    mockedListBookings
      .mockRejectedValueOnce(new Error('network is down'))
      .mockResolvedValueOnce(success([bookingMondayEarly]))

    const wrapper = mount(BookingsPage)
    await flushPromises()

    const alert = wrapper.get('[role="alert"]')
    expect(alert.text()).toContain('Не удалось загрузить Бронирования. Попробуйте ещё раз.')
    expect(buttonByText(wrapper, 'Повторить').exists()).toBe(true)

    await buttonByText(wrapper, 'Повторить').trigger('click')
    await flushPromises()

    expect(mockedListBookings).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Консультация')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('показывает ошибку ответа SDK и повторяет запрос', async () => {
    mockedListBookings
      .mockResolvedValueOnce(failure())
      .mockResolvedValueOnce(success([bookingTuesday]))

    const wrapper = mount(BookingsPage)
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('Не удалось загрузить Бронирования.')

    await buttonByText(wrapper, 'Повторить').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Быстрый созвон')
  })

  it('сохраняет данные при обновлении и ошибке, затем заменяет их после успеха', async () => {
    mockedListBookings.mockResolvedValueOnce(success([bookingMondayEarly]))

    const wrapper = mount(BookingsPage)
    await flushPromises()
    expect(wrapper.text()).toContain('Консультация')

    let resolveRefresh!: (value: ListResult) => void
    mockedListBookings.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveRefresh = resolve
      }),
    )

    await buttonByText(wrapper, 'Обновить').trigger('click')
    await nextTick()

    expect(wrapper.text()).toContain('Консультация')
    expect(wrapper.get('[role="status"]').text()).toBe('Обновление списка…')
    expect(buttonByText(wrapper, 'Обновление…').attributes('disabled')).toBeDefined()

    resolveRefresh(failure())
    await flushPromises()

    expect(wrapper.text()).toContain('Консультация')
    expect(wrapper.get('[role="alert"]').text()).toContain('Не удалось обновить Бронирования.')

    mockedListBookings.mockResolvedValueOnce(success([replacement]))
    await buttonByText(wrapper, 'Обновить').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Глубокий разбор')
    expect(wrapper.text()).toContain('Анна')
    expect(wrapper.text()).not.toContain('Консультация')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('показывает пустое сообщение после успешного обновления', async () => {
    mockedListBookings.mockResolvedValueOnce(success([bookingMondayEarly]))

    const wrapper = mount(BookingsPage)
    await flushPromises()
    expect(wrapper.text()).toContain('Консультация')

    mockedListBookings.mockResolvedValueOnce(success([]))
    await buttonByText(wrapper, 'Обновить').trigger('click')
    await flushPromises()

    expect(wrapper.text()).not.toContain('Консультация')
    expect(wrapper.text()).toContain('Предстоящих бронирований нет')
  })
})
