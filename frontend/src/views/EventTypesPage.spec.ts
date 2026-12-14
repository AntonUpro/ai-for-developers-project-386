import { flushPromises, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'
import { createEventType, listEventTypes, type ErrorResponse, type EventType } from '../api'
import EventTypesPage from './EventTypesPage.vue'

vi.mock('../api', () => ({
  createEventType: vi.fn(),
  listEventTypes: vi.fn(),
}))

type ListResult = {
  data?: EventType[]
  error?: { code: string; message: string }
}

type CreateResult = {
  data?: EventType
  error?: ErrorResponse
}

const mockedListEventTypes = listEventTypes as unknown as Mock<() => Promise<ListResult>>
const mockedCreateEventType = createEventType as unknown as Mock<
  (options: unknown) => Promise<CreateResult>
>

function success(data: EventType[]): ListResult {
  return { data }
}

function failure(): ListResult {
  return {
    error: { code: 'INTERNAL_ERROR', message: 'Внутренняя ошибка сервера.' },
  }
}

const eventTypeA: EventType = {
  id: 'consultation-30',
  name: 'Консультация',
  description: 'Разберём текущую задачу.',
  durationMinutes: 30,
}

const eventTypeB: EventType = {
  id: 'quick-5',
  name: 'Быстрый созвон',
  description: null,
  durationMinutes: 5,
}

const createdEventType: EventType = {
  id: 'alpha-20',
  name: 'Альфа',
  description: null,
  durationMinutes: 20,
}

function buttonByText(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find((item) => item.text() === text)
  if (!button) {
    throw new Error(`button "${text}" not found`)
  }
  return button
}

function inputValue(wrapper: ReturnType<typeof mount>, selector: string): string {
  return (wrapper.get(selector).element as HTMLInputElement | HTMLTextAreaElement).value
}

async function mountPage() {
  mockedListEventTypes.mockResolvedValueOnce(success([]))
  const wrapper = mount(EventTypesPage)
  await flushPromises()
  return wrapper
}

async function fillValidForm(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('#event-type-id').setValue('consultation-30')
  await wrapper.get('#event-type-name').setValue('Консультация')
  await wrapper.get('#event-type-description').setValue('Разберём текущую задачу.')
  await wrapper.get('#event-type-duration').setValue('30')
}

describe('EventTypesPage', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    mockedCreateEventType.mockReset()
  })

  it('показывает текстовый статус и skeleton при первой загрузке', async () => {
    let resolveRequest!: (value: ListResult) => void
    mockedListEventTypes.mockReturnValue(
      new Promise((resolve) => {
        resolveRequest = resolve
      }),
    )

    const wrapper = mount(EventTypesPage)
    await nextTick()

    expect(wrapper.get('[role="status"]').text()).toBe('Загрузка Типов событий…')
    expect(wrapper.findAll('.event-type-card--skeleton')).toHaveLength(2)

    resolveRequest(success([]))
    await flushPromises()

    expect(wrapper.find('.event-type-card--skeleton').exists()).toBe(false)
  })

  it('показывает пустое состояние', async () => {
    mockedListEventTypes.mockResolvedValue(success([]))

    const wrapper = mount(EventTypesPage)
    await flushPromises()

    expect(wrapper.text()).toContain('Типы событий ещё не созданы')
    expect(wrapper.find('.event-type-card').exists()).toBe(false)
  })

  it('показывает карточки и описание только при его наличии', async () => {
    mockedListEventTypes.mockResolvedValue(success([eventTypeA, eventTypeB]))

    const wrapper = mount(EventTypesPage)
    await flushPromises()

    const cards = wrapper.findAll('.event-type-card')
    expect(cards).toHaveLength(2)

    expect(cards[0].get('h2').text()).toBe('Консультация')
    expect(cards[0].get('.event-type-card__id').text()).toBe('consultation-30')
    expect(cards[0].get('.event-type-card__duration').text()).toBe('30 минут')
    expect(cards[0].get('.event-type-card__description').text()).toBe('Разберём текущую задачу.')

    expect(cards[1].get('h2').text()).toBe('Быстрый созвон')
    expect(cards[1].get('.event-type-card__id').text()).toBe('quick-5')
    expect(cards[1].get('.event-type-card__duration').text()).toBe('5 минут')
    expect(cards[1].find('.event-type-card__description').exists()).toBe(false)
  })

  it('показывает ошибку первой загрузки и повторяет запрос по кнопке', async () => {
    mockedListEventTypes
      .mockRejectedValueOnce(new Error('network is down'))
      .mockResolvedValueOnce(success([eventTypeA]))

    const wrapper = mount(EventTypesPage)
    await flushPromises()

    const alert = wrapper.get('[role="alert"]')
    expect(alert.text()).toContain('Не удалось загрузить Типы событий. Попробуйте ещё раз.')
    expect(buttonByText(wrapper, 'Повторить').exists()).toBe(true)

    await buttonByText(wrapper, 'Повторить').trigger('click')
    await flushPromises()

    expect(mockedListEventTypes).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Консультация')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('показывает ошибку ответа SDK и повторяет запрос', async () => {
    mockedListEventTypes
      .mockResolvedValueOnce(failure())
      .mockResolvedValueOnce(success([eventTypeB]))

    const wrapper = mount(EventTypesPage)
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('Не удалось загрузить Типы событий.')

    await buttonByText(wrapper, 'Повторить').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Быстрый созвон')
  })

  it('сохраняет данные при обновлении и ошибке, затем заменяет их после успеха', async () => {
    mockedListEventTypes.mockResolvedValueOnce(success([eventTypeA]))

    const wrapper = mount(EventTypesPage)
    await flushPromises()
    expect(wrapper.text()).toContain('Консультация')

    let resolveRefresh!: (value: ListResult) => void
    mockedListEventTypes.mockReturnValueOnce(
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
    expect(wrapper.get('[role="alert"]').text()).toContain('Не удалось обновить Типы событий.')

    mockedListEventTypes.mockResolvedValueOnce(success([eventTypeB]))
    await buttonByText(wrapper, 'Обновить').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Быстрый созвон')
    expect(wrapper.text()).not.toContain('Консультация')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('показывает форму с примером id, подсказкой формата, описанием и шагом длительности', async () => {
    const wrapper = await mountPage()

    expect(wrapper.get('#event-type-id').attributes('placeholder')).toBe('consultation-30')
    expect(wrapper.get('#event-type-id-hint').text()).toContain('Строчные латинские буквы')
    expect(wrapper.find('#event-type-description').element.tagName).toBe('TEXTAREA')
    expect(wrapper.get('#event-type-duration').attributes('step')).toBe('5')
    expect(wrapper.get('#event-type-duration').attributes('min')).toBe('5')
    expect(wrapper.get('#event-type-duration').attributes('max')).toBe('480')
  })

  it('не проверяет поля при первом вводе и проверяет их при отправке', async () => {
    const wrapper = await mountPage()

    await wrapper.get('#event-type-id').setValue('Bad ID')
    expect(wrapper.find('#event-type-id-error').exists()).toBe(false)

    await wrapper.get('form').trigger('submit')
    await nextTick()

    expect(mockedCreateEventType).not.toHaveBeenCalled()
    expect(wrapper.get('#event-type-id-error').text()).toContain('строчные латинские буквы')
    expect(wrapper.get('#event-type-name-error').text()).toContain('Укажите название')
    expect(wrapper.get('#event-type-duration-error').text()).toContain('Укажите длительность')

    const idInput = wrapper.get('#event-type-id')
    expect(idInput.attributes('aria-invalid')).toBe('true')
    expect(idInput.attributes('aria-describedby')).toContain('event-type-id-error')

    await idInput.setValue('valid-id')
    expect(wrapper.find('#event-type-id-error').exists()).toBe(false)

    await wrapper.get('#event-type-name').setValue('Консультация')
    await wrapper.get('#event-type-duration').setValue('30')
    expect(wrapper.find('#event-type-name-error').exists()).toBe(false)
    expect(wrapper.find('#event-type-duration-error').exists()).toBe(false)
  })

  it('блокирует повторную отправку, очищает форму и вставляет элемент по сортировке', async () => {
    mockedListEventTypes.mockResolvedValueOnce(success([
      { id: 'zulu-30', name: 'Ясный', description: null, durationMinutes: 30 },
    ]))
    const wrapper = mount(EventTypesPage, { attachTo: document.body })
    await flushPromises()

    let resolveCreate!: (value: CreateResult) => void
    mockedCreateEventType.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveCreate = resolve
      }),
    )

    await fillValidForm(wrapper)
    await wrapper.get('form').trigger('submit')
    await nextTick()

    const submitButton = buttonByText(wrapper, 'Создание…')
    expect(submitButton.attributes('disabled')).toBeDefined()
    expect(wrapper.get('#event-type-id').attributes('disabled')).toBeDefined()
    expect(wrapper.get('#event-type-name').attributes('disabled')).toBeDefined()
    expect(wrapper.get('#event-type-description').attributes('disabled')).toBeDefined()
    expect(wrapper.get('#event-type-duration').attributes('disabled')).toBeDefined()

    await wrapper.get('form').trigger('submit')
    expect(mockedCreateEventType).toHaveBeenCalledTimes(1)

    resolveCreate({ data: createdEventType })
    await flushPromises()

    expect(mockedCreateEventType.mock.calls[0][0]).toEqual({
      body: {
        id: 'consultation-30',
        name: 'Консультация',
        description: 'Разберём текущую задачу.',
        durationMinutes: 30,
      },
    })

    expect(inputValue(wrapper, '#event-type-id')).toBe('')
    expect(inputValue(wrapper, '#event-type-name')).toBe('')
    expect(inputValue(wrapper, '#event-type-description')).toBe('')
    expect(inputValue(wrapper, '#event-type-duration')).toBe('')

    const successMessage = wrapper.get('.create-card__success')
    expect(successMessage.text()).toBe('Тип события создан')
    expect(document.activeElement).toBe(successMessage.element)

    const headings = wrapper.findAll('.event-type-card h2').map((item) => item.text())
    expect(headings).toEqual(['Альфа', 'Ясный'])
    expect(wrapper.text()).toContain('Тип события создан')

    wrapper.unmount()
  })

  it('отправляет null вместо пустого описания', async () => {
    const wrapper = await mountPage()
    mockedCreateEventType.mockResolvedValueOnce({ data: createdEventType })

    await wrapper.get('#event-type-id').setValue('alpha-20')
    await wrapper.get('#event-type-name').setValue('Альфа')
    await wrapper.get('#event-type-description').setValue('   ')
    await wrapper.get('#event-type-duration').setValue('20')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(mockedCreateEventType.mock.calls[0][0]).toEqual({
      body: {
        id: 'alpha-20',
        name: 'Альфа',
        description: null,
        durationMinutes: 20,
      },
    })
  })

  it('показывает ошибки полей от VALIDATION_ERROR и сохраняет введённые значения', async () => {
    const wrapper = await mountPage()
    mockedCreateEventType.mockResolvedValueOnce({
      error: {
        code: 'VALIDATION_ERROR',
        message: 'Проверьте корректность заполнения полей.',
        fieldErrors: [
          { field: 'name', message: 'Название уже занято в другом поле.' },
        ],
      },
    })

    await fillValidForm(wrapper)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('#event-type-name-error').text()).toBe('Название уже занято в другом поле.')
    expect(wrapper.get('#event-type-name').attributes('aria-invalid')).toBe('true')
    expect(inputValue(wrapper, '#event-type-id')).toBe('consultation-30')
    expect(inputValue(wrapper, '#event-type-name')).toBe('Консультация')
    expect(inputValue(wrapper, '#event-type-duration')).toBe('30')
    expect(wrapper.get('#event-type-id').attributes('disabled')).toBeUndefined()
    expect(wrapper.find('.create-form__error').exists()).toBe(false)
    expect(mockedCreateEventType).toHaveBeenCalledTimes(1)
  })

  it('показывает EVENT_TYPE_EXISTS у id и сохраняет данные формы', async () => {
    const wrapper = await mountPage()
    mockedCreateEventType.mockResolvedValueOnce({
      error: {
        code: 'EVENT_TYPE_EXISTS',
        message: 'Тип события с таким id уже существует.',
      },
    })

    await fillValidForm(wrapper)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('#event-type-id-error').text()).toBe('Тип события с таким id уже существует.')
    expect(inputValue(wrapper, '#event-type-id')).toBe('consultation-30')
    expect(inputValue(wrapper, '#event-type-name')).toBe('Консультация')
    expect(wrapper.find('.event-type-card').exists()).toBe(false)

    await wrapper.get('#event-type-id').setValue('consultation-45')
    expect(wrapper.find('#event-type-id-error').exists()).toBe(false)
  })

  it('показывает общее сообщение при сетевом сбое и не повторяет запрос', async () => {
    const wrapper = await mountPage()
    mockedCreateEventType.mockRejectedValueOnce(new Error('network is down'))

    await fillValidForm(wrapper)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('.create-form__error').text()).toBe(
      'Не удалось создать Тип события. Попробуйте ещё раз.',
    )
    expect(inputValue(wrapper, '#event-type-id')).toBe('consultation-30')
    expect(wrapper.get('#event-type-id').attributes('disabled')).toBeUndefined()
    expect(mockedCreateEventType).toHaveBeenCalledTimes(1)
  })

  it('показывает общее сообщение при 500 и сохраняет введённые значения', async () => {
    const wrapper = await mountPage()
    mockedCreateEventType.mockResolvedValueOnce({
      error: {
        code: 'INTERNAL_ERROR',
        message: 'Внутренняя ошибка сервера. Попробуйте ещё раз позже.',
      },
    })

    await fillValidForm(wrapper)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(wrapper.get('.create-form__error').text()).toBe(
      'Не удалось создать Тип события. Попробуйте ещё раз.',
    )
    expect(inputValue(wrapper, '#event-type-name')).toBe('Консультация')
    expect(mockedCreateEventType).toHaveBeenCalledTimes(1)
  })
})
