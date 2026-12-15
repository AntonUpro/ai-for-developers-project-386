import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import {
  createBooking,
  listEventTypes,
  listSlots,
  type Booking,
  type CreateBookingRequest,
  type EventType,
  type Slot,
} from '../api'
import BookingPage from './BookingPage.vue'

vi.mock('../api', () => ({
  createBooking: vi.fn(),
  listEventTypes: vi.fn(),
  listSlots: vi.fn(),
}))

type SdkError = {
  code: string
  message: string
  fieldErrors?: Array<{ field: string; message: string }>
}
type ListEventTypesResult = { data?: EventType[]; error?: SdkError }
type ListSlotsResult = { data?: Slot[]; error?: SdkError }
type ListSlotsOptions = { path: { eventTypeId: string } }
type CreateBookingOptions = { body: CreateBookingRequest }
type CreateBookingResult = { data?: Booking; error?: SdkError }

const mockedListEventTypes = listEventTypes as unknown as Mock<() => Promise<ListEventTypesResult>>
const mockedListSlots = listSlots as unknown as Mock<
  (options: ListSlotsOptions) => Promise<ListSlotsResult>
>
const mockedCreateBooking = createBooking as unknown as Mock<
  (options: CreateBookingOptions) => Promise<CreateBookingResult>
>

const eventTypeA: EventType = {
  id: 'consultation-30',
  name: 'Консультация',
  description: 'Разберём текущую задачу.',
  durationMinutes: 30,
}

const eventTypeB: EventType = {
  id: 'deep-60',
  name: 'Глубокий разбор',
  description: null,
  durationMinutes: 60,
}

const slotA1: Slot = {
  startAt: '2026-06-15T06:30:00Z',
  endAt: '2026-06-15T07:00:00Z',
}

const slotA2: Slot = {
  startAt: '2026-06-15T07:00:00Z',
  endAt: '2026-06-15T07:30:00Z',
}

const slotA3: Slot = {
  startAt: '2026-06-16T06:00:00Z',
  endAt: '2026-06-16T06:30:00Z',
}

const slotB1: Slot = {
  startAt: '2026-06-17T06:00:00Z',
  endAt: '2026-06-17T07:00:00Z',
}

const createdBooking: Booking = {
  id: '11111111-2222-3333-4444-555555555555',
  eventType: eventTypeA,
  guestName: 'Иван',
  guestEmail: 'guest@example.com',
  startAt: slotA1.startAt,
  endAt: slotA1.endAt,
}

function eventTypesSuccess(data: EventType[]): ListEventTypesResult {
  return { data }
}

function slotsSuccess(data: Slot[]): ListSlotsResult {
  return { data }
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text() === text)
  if (!button) {
    throw new Error(`button "${text}" not found`)
  }
  return button
}

function mountPage(attachTo?: HTMLElement) {
  return mount(BookingPage, {
    attachTo,
    global: {
      stubs: {
        RouterLink: RouterLinkStub,
      },
    },
  })
}

function defaultImplementations() {
  mockedListEventTypes.mockResolvedValue(eventTypesSuccess([eventTypeA, eventTypeB]))
  mockedListSlots.mockImplementation((options) =>
    Promise.resolve(
      options.path.eventTypeId === eventTypeA.id
        ? slotsSuccess([slotA1, slotA2, slotA3])
        : slotsSuccess([slotB1]),
    ),
  )
}

describe('BookingPage', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-06-15T06:00:00Z'))
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('показывает текстовый статус и skeleton при первой загрузке', async () => {
    let resolveEventTypes!: (value: ListEventTypesResult) => void
    mockedListEventTypes.mockReturnValue(
      new Promise((resolve) => {
        resolveEventTypes = resolve
      }),
    )

    const wrapper = mountPage()
    await nextTick()

    expect(wrapper.get('[role="status"]').text()).toBe('Загрузка Типов событий…')
    expect(wrapper.findAll('.booking-skeleton__card')).toHaveLength(3)
    expect(wrapper.findAll('.booking-skeleton__day')).toHaveLength(14)
    expect(wrapper.findAll('.booking-skeleton__slot')).toHaveLength(3)

    resolveEventTypes(eventTypesSuccess([]))
    await flushPromises()

    expect(wrapper.find('.booking-skeleton__card').exists()).toBe(false)
    expect(wrapper.text()).toContain('Типы событий ещё не созданы')
  })

  it('выбирает первый Тип события и первую доступную дату, не выбирая Слот', async () => {
    defaultImplementations()

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.findAll('[data-date]')).toHaveLength(14)
    expect(wrapper.get('[data-date="2026-06-15"]').attributes('data-date')).toBe('2026-06-15')
    expect(wrapper.get('[data-date="2026-06-28"]').attributes('data-date')).toBe('2026-06-28')

    expect(wrapper.get('[data-event-type="consultation-30"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-event-type="deep-60"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-date="2026-06-15"]').attributes('aria-pressed')).toBe('true')

    expect(wrapper.get('[data-event-type="consultation-30"]').text()).toContain('Консультация')
    expect(wrapper.get('[data-event-type="consultation-30"]').text()).toContain('30 минут')
    expect(wrapper.get('[data-event-type="consultation-30"]').text()).toContain('Разберём текущую задачу.')
    expect(wrapper.get('[data-event-type="deep-60"]').text()).toContain('60 минут')
    expect(wrapper.get('[data-event-type="deep-60"]').text()).not.toContain('Разберём текущую задачу.')

    const summary = wrapper.get('.booking-summary')
    expect(summary.text()).toContain('Консультация')
    expect(summary.text()).toContain('15 июня 2026, понедельник')
    expect(summary.text()).toContain('не выбран')

    expect(wrapper.findAll('.slot-button--selected')).toHaveLength(0)
    expect(wrapper.findAll('.slot-button')).toHaveLength(2)
    expect(wrapper.text()).toContain('09:30–10:00')
  })

  it('отключает выходные и дни без Слотов', async () => {
    defaultImplementations()

    const wrapper = mountPage()
    await flushPromises()

    for (const weekend of ['2026-06-20', '2026-06-21', '2026-06-27', '2026-06-28']) {
      expect(wrapper.get(`[data-date="${weekend}"]`).attributes('disabled')).toBeDefined()
    }
    expect(wrapper.get('[data-date="2026-06-15"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-date="2026-06-16"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.get('[data-date="2026-06-18"]').attributes('disabled')).toBeDefined()
  })

  it('выбирает Слот, меняет дату и Тип события без перезагрузки страницы', async () => {
    defaultImplementations()

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get(`[data-start-at="${slotA1.startAt}"]`).trigger('click')
    expect(wrapper.get(`[data-start-at="${slotA1.startAt}"]`).attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('.booking-summary').text()).toContain('09:30–10:00')

    await wrapper.get('[data-date="2026-06-16"]').trigger('click')
    expect(wrapper.get('[data-date="2026-06-16"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('.slot-button')).toHaveLength(1)
    expect(wrapper.findAll('.slot-button--selected')).toHaveLength(0)
    expect(wrapper.get('.booking-summary').text()).toContain('не выбран')

    await wrapper.get('[data-event-type="deep-60"]').trigger('click')
    await flushPromises()

    expect(mockedListSlots).toHaveBeenLastCalledWith({ path: { eventTypeId: 'deep-60' } })
    expect(wrapper.get('[data-event-type="deep-60"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('[data-event-type="consultation-30"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.get('[data-date="2026-06-17"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('.booking-summary').text()).toContain('Глубокий разбор')
    expect(wrapper.get('.booking-summary').text()).toContain('17 июня 2026, среда')
    expect(wrapper.get('.booking-summary').text()).toContain('не выбран')

    await wrapper.get(`[data-start-at="${slotB1.startAt}"]`).trigger('click')
    expect(wrapper.get('.booking-summary').text()).toContain('09:00–10:00')
  })

  it('показывает ошибку загрузки Типов событий и повторяет запрос', async () => {
    mockedListEventTypes
      .mockRejectedValueOnce(new Error('network is down'))
      .mockResolvedValueOnce(eventTypesSuccess([eventTypeA]))
    mockedListSlots.mockResolvedValue(slotsSuccess([slotA1]))

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain(
      'Не удалось загрузить Типы событий. Попробуйте ещё раз.',
    )

    await buttonByText(wrapper, 'Повторить').trigger('click')
    await flushPromises()

    expect(mockedListEventTypes).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Консультация')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('показывает ошибку загрузки Слотов и повторяет запрос', async () => {
    mockedListEventTypes.mockResolvedValue(eventTypesSuccess([eventTypeA]))
    mockedListSlots
      .mockRejectedValueOnce(new Error('network is down'))
      .mockResolvedValueOnce(slotsSuccess([slotA1]))

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain(
      'Не удалось загрузить Слоты. Попробуйте ещё раз.',
    )

    await buttonByText(wrapper, 'Повторить').trigger('click')
    await flushPromises()

    expect(mockedListSlots).toHaveBeenCalledTimes(2)
    expect(wrapper.findAll('.slot-button')).toHaveLength(1)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('объясняет пустой календарь и обновляет список Слотов', async () => {
    mockedListEventTypes.mockResolvedValue(eventTypesSuccess([eventTypeA]))
    mockedListSlots
      .mockResolvedValueOnce(slotsSuccess([]))
      .mockResolvedValueOnce(slotsSuccess([slotA1]))

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.text()).toContain('нет свободных Слотов')
    expect(wrapper.text()).toContain('другой Тип события')
    expect(wrapper.get('[data-date="2026-06-15"]').attributes('disabled')).toBeDefined()

    await buttonByText(wrapper, 'Обновить список').trigger('click')
    await flushPromises()

    expect(mockedListSlots).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[data-date="2026-06-15"]').attributes('disabled')).toBeUndefined()
    expect(wrapper.findAll('.slot-button')).toHaveLength(1)
  })

  it('показывает «Тип события не найден» и возвращает к выбору', async () => {
    mockedListEventTypes.mockResolvedValue(eventTypesSuccess([eventTypeA]))
    mockedListSlots.mockResolvedValue({
      error: { code: 'EVENT_TYPE_NOT_FOUND', message: 'Тип события не найден.' },
    })

    const wrapper = mountPage(document.body)
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('Тип события не найден.')
    expect(wrapper.find('.booking-summary').exists()).toBe(false)
    expect(wrapper.get('[data-event-type="consultation-30"]').attributes('aria-pressed')).toBe('false')
    expect(wrapper.findAll('.slot-button')).toHaveLength(0)

    await buttonByText(wrapper, 'Выбрать другой Тип события').trigger('click')
    await nextTick()
    expect(document.activeElement).toBe(wrapper.get('[data-event-type="consultation-30"]').element)

    wrapper.unmount()
  })

  it('показывает skeleton Слотов во время загрузки', async () => {
    mockedListEventTypes.mockResolvedValue(eventTypesSuccess([eventTypeA]))
    let resolveSlots!: (value: ListSlotsResult) => void
    mockedListSlots.mockReturnValue(
      new Promise((resolve) => {
        resolveSlots = resolve
      }),
    )

    const wrapper = mountPage()
    await flushPromises()

    expect(wrapper.get('[role="status"]').text()).toBe('Загрузка Слотов…')
    expect(wrapper.findAll('.booking-skeleton__slot')).toHaveLength(4)
    expect(wrapper.text()).toContain('Консультация')

    resolveSlots(slotsSuccess([slotA1]))
    await flushPromises()

    expect(wrapper.find('.booking-skeleton__slot').exists()).toBe(false)
    expect(wrapper.findAll('.slot-button')).toHaveLength(1)
  })

  it('требует Слот, имя и корректный email перед созданием Бронирования', async () => {
    defaultImplementations()

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get('.booking-form').trigger('submit')
    expect(mockedCreateBooking).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Выберите Слот.')
    expect(wrapper.get('#booking-slot-error').attributes('role')).toBe('alert')

    await wrapper.get(`[data-start-at="${slotA1.startAt}"]`).trigger('click')
    await wrapper.get('.booking-form').trigger('submit')

    expect(mockedCreateBooking).not.toHaveBeenCalled()
    expect(wrapper.get('#booking-guest-name-error').text()).toBe('Укажите имя.')
    expect(wrapper.get('#booking-guest-email-error').text()).toBe('Укажите email.')
    expect(wrapper.get('#booking-guest-name').attributes('aria-invalid')).toBe('true')
    expect(wrapper.get('#booking-guest-email').attributes('aria-invalid')).toBe('true')

    await wrapper.get('#booking-guest-name').setValue('   ')
    await wrapper.get('#booking-guest-email').setValue('not-an-email')
    await wrapper.get('.booking-form').trigger('submit')

    expect(mockedCreateBooking).not.toHaveBeenCalled()
    expect(wrapper.get('#booking-guest-name-error').text()).toBe('Укажите имя.')
    expect(wrapper.get('#booking-guest-email-error').text()).toBe('Укажите корректный email.')
  })

  it('создаёт Бронирование, исключает повторную отправку и показывает подтверждение', async () => {
    defaultImplementations()
    let resolveCreate!: (value: CreateBookingResult) => void
    mockedCreateBooking.mockReturnValue(
      new Promise((resolve) => {
        resolveCreate = resolve
      }),
    )

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get(`[data-start-at="${slotA1.startAt}"]`).trigger('click')
    await wrapper.get('#booking-guest-name').setValue('  Иван  ')
    await wrapper.get('#booking-guest-email').setValue('  guest@example.com  ')
    await wrapper.get('.booking-form').trigger('submit')
    await nextTick()

    expect(mockedCreateBooking).toHaveBeenCalledTimes(1)
    expect(mockedCreateBooking).toHaveBeenCalledWith({
      body: {
        eventTypeId: 'consultation-30',
        startAt: slotA1.startAt,
        guestName: 'Иван',
        guestEmail: 'guest@example.com',
      },
    })
    expect(buttonByText(wrapper, 'Создание…').attributes('disabled')).toBeDefined()

    await wrapper.get('.booking-form').trigger('submit')
    expect(mockedCreateBooking).toHaveBeenCalledTimes(1)

    resolveCreate({ data: createdBooking })
    await flushPromises()

    const confirmation = wrapper.get('.booking-confirmation')
    expect(confirmation.get('h2').text()).toBe('Бронирование подтверждено')
    expect(confirmation.text()).toContain('Консультация')
    expect(confirmation.text()).toContain('15 июня 2026, понедельник')
    expect(confirmation.text()).toContain('09:30–10:00')
    expect(confirmation.text()).toContain('30 минут')
    expect(confirmation.text()).toContain('Иван')
    expect(confirmation.text()).toContain('guest@example.com')
    expect(confirmation.get('code').text()).toBe('11111111-2222-3333-4444-555555555555')
    expect(wrapper.find('.booking-page__layout').exists()).toBe(false)

    await buttonByText(wrapper, 'Создать ещё одно Бронирование').trigger('click')
    await flushPromises()

    expect(wrapper.find('.booking-confirmation').exists()).toBe(false)
    expect(wrapper.find('.booking-page__layout').exists()).toBe(true)
    expect((wrapper.get('#booking-guest-name').element as HTMLInputElement).value).toBe('')
    expect((wrapper.get('#booking-guest-email').element as HTMLInputElement).value).toBe('')
    expect(mockedListEventTypes).toHaveBeenCalledTimes(2)
    expect(wrapper.findAll('.slot-button--selected')).toHaveLength(0)
  })

  it('сохраняет данные и очищает занятый Слот при конфликте SLOT_OCCUPIED', async () => {
    mockedListEventTypes.mockResolvedValue(eventTypesSuccess([eventTypeA]))
    mockedListSlots
      .mockResolvedValueOnce(slotsSuccess([slotA1, slotA2]))
      .mockResolvedValueOnce(slotsSuccess([slotA2]))
    mockedCreateBooking.mockResolvedValue({
      error: { code: 'SLOT_OCCUPIED', message: 'Это время уже занято. Выберите другой Слот.' },
    })

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get(`[data-start-at="${slotA1.startAt}"]`).trigger('click')
    await wrapper.get('#booking-guest-name').setValue('Иван')
    await wrapper.get('#booking-guest-email').setValue('guest@example.com')
    await wrapper.get('.booking-form').trigger('submit')
    await flushPromises()

    expect(mockedCreateBooking).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Это время уже занято. Выберите другой Слот.')
    expect(mockedListSlots).toHaveBeenCalledTimes(2)
    expect(wrapper.find(`[data-start-at="${slotA1.startAt}"]`).exists()).toBe(false)
    expect(wrapper.find(`[data-start-at="${slotA2.startAt}"]`).exists()).toBe(true)
    expect(wrapper.findAll('.slot-button--selected')).toHaveLength(0)
    expect((wrapper.get('#booking-guest-name').element as HTMLInputElement).value).toBe('Иван')
    expect((wrapper.get('#booking-guest-email').element as HTMLInputElement).value).toBe(
      'guest@example.com',
    )
    expect(wrapper.get('[data-date="2026-06-15"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.find('.booking-confirmation').exists()).toBe(false)

    await nextTick()
    expect(mockedCreateBooking).toHaveBeenCalledTimes(1)
  })

  it('сохраняет данные и предлагает обновить список при SLOT_UNAVAILABLE', async () => {
    mockedListEventTypes.mockResolvedValue(eventTypesSuccess([eventTypeA]))
    mockedListSlots
      .mockResolvedValueOnce(slotsSuccess([slotA1, slotA2]))
      .mockResolvedValueOnce(slotsSuccess([slotA2]))
    mockedCreateBooking.mockResolvedValue({
      error: {
        code: 'SLOT_UNAVAILABLE',
        message: 'Выбранный Слот больше недоступен. Обновите список и выберите другое время.',
      },
    })

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get(`[data-start-at="${slotA1.startAt}"]`).trigger('click')
    await wrapper.get('#booking-guest-name').setValue('Иван')
    await wrapper.get('#booking-guest-email').setValue('guest@example.com')
    await wrapper.get('.booking-form').trigger('submit')
    await flushPromises()

    expect(mockedCreateBooking).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain(
      'Выбранный Слот больше недоступен. Обновите список и выберите другое время.',
    )
    expect(wrapper.text()).toContain('Обновить список')
    expect(wrapper.findAll('.slot-button--selected')).toHaveLength(0)
    expect((wrapper.get('#booking-guest-name').element as HTMLInputElement).value).toBe('Иван')
    expect((wrapper.get('#booking-guest-email').element as HTMLInputElement).value).toBe(
      'guest@example.com',
    )

    await nextTick()
    expect(mockedCreateBooking).toHaveBeenCalledTimes(1)
  })

  it('показывает серверные ошибки полей Гостя', async () => {
    defaultImplementations()
    mockedCreateBooking.mockResolvedValue({
      error: {
        code: 'VALIDATION_ERROR',
        message: 'Проверьте корректность заполнения полей.',
        fieldErrors: [
          { field: 'guestName', message: 'Имя должно содержать не больше 100 символов.' },
          { field: 'guestEmail', message: 'Укажите корректный email.' },
        ],
      },
    })

    const wrapper = mountPage()
    await flushPromises()

    await wrapper.get(`[data-start-at="${slotA1.startAt}"]`).trigger('click')
    await wrapper.get('#booking-guest-name').setValue('Иван')
    await wrapper.get('#booking-guest-email').setValue('guest@example.com')
    await wrapper.get('.booking-form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('#booking-guest-name-error').text()).toBe(
      'Имя должно содержать не больше 100 символов.',
    )
    expect(wrapper.get('#booking-guest-email-error').text()).toBe('Укажите корректный email.')
  })

  it('выстраивает панели в порядке Тип события → календарь → Слоты', async () => {
    defaultImplementations()

    const wrapper = mountPage()
    await flushPromises()

    const panels = wrapper.findAll('.booking-page__layout > .booking-panel')
    expect(panels).toHaveLength(3)
    expect(panels[0].get('h2').text()).toBe('Тип события')
    expect(panels[1].get('h2').text()).toBe('Дата')
    expect(panels[2].get('h2').text()).toBe('Слоты')
  })
})
