<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { listEventTypes, listSlots, type EventType, type Slot } from '../api'

const weekdayNames = ['вс', 'пн', 'вт', 'ср', 'чт', 'пт', 'сб']
const monthNames = [
  'янв',
  'фев',
  'мар',
  'апр',
  'май',
  'июн',
  'июл',
  'авг',
  'сен',
  'окт',
  'ноя',
  'дек',
]
const longMonthNames = [
  'января',
  'февраля',
  'марта',
  'апреля',
  'мая',
  'июня',
  'июля',
  'августа',
  'сентября',
  'октября',
  'ноября',
  'декабря',
]
const longWeekdayNames = [
  'воскресенье',
  'понедельник',
  'вторник',
  'среда',
  'четверг',
  'пятница',
  'суббота',
]

interface CalendarDay {
  key: string
  weekday: number
  day: number
  month: string
  isWeekend: boolean
  slotCount: number
}

const moscowDateFormatter = new Intl.DateTimeFormat('en-US', {
  timeZone: 'Europe/Moscow',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
})
const moscowTimeFormatter = new Intl.DateTimeFormat('ru-RU', {
  timeZone: 'Europe/Moscow',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
})

function moscowDateKey(date: Date): string {
  const parts = moscowDateFormatter.formatToParts(date)
  const year = parts.find((part) => part.type === 'year')?.value ?? '0000'
  const month = parts.find((part) => part.type === 'month')?.value ?? '00'
  const day = parts.find((part) => part.type === 'day')?.value ?? '00'
  return `${year}-${month}-${day}`
}

function parseDateKey(key: string): { year: number; month: number; day: number } {
  const [year, month, day] = key.split('-').map(Number)
  return { year, month, day }
}

function addDays(key: string, days: number): string {
  const { year, month, day } = parseDateKey(key)
  const date = new Date(Date.UTC(year, month - 1, day + days))
  return [
    date.getUTCFullYear(),
    String(date.getUTCMonth() + 1).padStart(2, '0'),
    String(date.getUTCDate()).padStart(2, '0'),
  ].join('-')
}

function weekdayOf(key: string): number {
  const { year, month, day } = parseDateKey(key)
  return new Date(Date.UTC(year, month - 1, day)).getUTCDay()
}

function formatLongDate(key: string): string {
  const { year, month, day } = parseDateKey(key)
  return `${day} ${longMonthNames[month - 1]} ${year}, ${longWeekdayNames[weekdayOf(key)]}`
}

function formatMoscowTime(value: string): string {
  return moscowTimeFormatter.format(new Date(value))
}

function formatDuration(minutes: number): string {
  const mod10 = minutes % 10
  const mod100 = minutes % 100
  if (mod10 === 1 && mod100 !== 11) {
    return `${minutes} минута`
  }
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) {
    return `${minutes} минуты`
  }
  return `${minutes} минут`
}

const eventTypes = ref<EventType[]>([])
const eventTypesLoading = ref(false)
const eventTypesLoaded = ref(false)
const eventTypesError = ref(false)

const slots = ref<Slot[]>([])
const slotsLoading = ref(false)
const slotsLoaded = ref(false)
const slotsError = ref(false)
const eventTypeNotFound = ref(false)

const selectedEventTypeId = ref('')
const selectedDateKey = ref('')
const selectedSlotStartAt = ref<string | null>(null)

const todayKey = ref(moscowDateKey(new Date()))
let slotsRequest = 0

const selectedEventType = computed(
  () => eventTypes.value.find((item) => item.id === selectedEventTypeId.value) ?? null,
)

const slotsByDate = computed(() => {
  const grouped = new Map<string, Slot[]>()
  for (const slot of slots.value) {
    const key = moscowDateKey(new Date(slot.startAt))
    const bucket = grouped.get(key)
    if (bucket === undefined) {
      grouped.set(key, [slot])
    } else {
      bucket.push(slot)
    }
  }
  return grouped
})

const calendarDays = computed<CalendarDay[]>(() => {
  const days: CalendarDay[] = []
  for (let offset = 0; offset < 14; offset += 1) {
    const key = addDays(todayKey.value, offset)
    const { month, day } = parseDateKey(key)
    const weekday = weekdayOf(key)
    days.push({
      key,
      weekday,
      day,
      month: monthNames[month - 1] ?? '',
      isWeekend: weekday === 0 || weekday === 6,
      slotCount: slotsByDate.value.get(key)?.length ?? 0,
    })
  }
  return days
})

const selectedDateDays = computed(
  () => calendarDays.value.find((day) => day.key === selectedDateKey.value) ?? null,
)

const selectedDateSlots = computed(
  () => slotsByDate.value.get(selectedDateKey.value) ?? [],
)

const selectedSlot = computed(
  () =>
    selectedDateSlots.value.find((slot) => slot.startAt === selectedSlotStartAt.value) ?? null,
)

const summaryDate = computed(() =>
  selectedDateKey.value === '' ? 'не выбрана' : formatLongDate(selectedDateKey.value),
)

const summaryTime = computed(() => {
  if (selectedSlot.value === null) {
    return 'не выбран'
  }
  return `${formatMoscowTime(selectedSlot.value.startAt)}–${formatMoscowTime(selectedSlot.value.endAt)}`
})

function chooseDate(preferCurrent: boolean) {
  const current = selectedDateKey.value
  if (preferCurrent) {
    const currentDay = calendarDays.value.find((day) => day.key === current)
    if (currentDay !== undefined && currentDay.slotCount > 0) {
      return
    }
  }
  const firstAvailable = calendarDays.value.find((day) => day.slotCount > 0)
  selectedDateKey.value = firstAvailable?.key ?? ''
}

async function loadSlots(preferCurrentDate: boolean) {
  const eventTypeId = selectedEventTypeId.value
  if (eventTypeId === '') {
    slots.value = []
    selectedSlotStartAt.value = null
    return
  }

  const request = ++slotsRequest
  slotsLoading.value = true
  slotsLoaded.value = false
  slotsError.value = false
  eventTypeNotFound.value = false
  slots.value = []
  selectedSlotStartAt.value = null

  try {
    const result = await listSlots({ path: { eventTypeId } })
    if (request !== slotsRequest) {
      return
    }
    if (result.error !== undefined || result.data === undefined) {
      if (result.error?.code === 'EVENT_TYPE_NOT_FOUND') {
        eventTypeNotFound.value = true
        selectedEventTypeId.value = ''
        selectedDateKey.value = ''
        slots.value = []
        slotsLoaded.value = true
        return
      }
      slotsError.value = true
      return
    }

    slots.value = result.data
    slotsLoaded.value = true
    chooseDate(preferCurrentDate)
  } catch {
    if (request === slotsRequest) {
      slotsError.value = true
    }
  } finally {
    if (request === slotsRequest) {
      slotsLoading.value = false
    }
  }
}

async function loadEventTypes() {
  eventTypesLoading.value = true
  eventTypesError.value = false

  let firstEventType: EventType | undefined
  try {
    const result = await listEventTypes()
    if (result.error !== undefined || result.data === undefined) {
      eventTypesError.value = true
      return
    }

    eventTypes.value = result.data
    eventTypesLoaded.value = true
    eventTypesError.value = false
    firstEventType = result.data[0]
  } catch {
    eventTypesError.value = true
  } finally {
    eventTypesLoading.value = false
  }

  if (firstEventType === undefined) {
    selectedEventTypeId.value = ''
    slots.value = []
    slotsLoaded.value = true
    return
  }

  selectedEventTypeId.value = firstEventType.id
  await loadSlots(false)
}

function retryEventTypes() {
  if (eventTypesLoading.value) {
    return
  }
  void loadEventTypes()
}

function refreshSlots() {
  if (slotsLoading.value) {
    return
  }
  todayKey.value = moscowDateKey(new Date())
  void loadSlots(true)
}

function selectEventType(eventTypeId: string) {
  if (eventTypeId === selectedEventTypeId.value) {
    return
  }
  selectedEventTypeId.value = eventTypeId
  selectedDateKey.value = ''
  selectedSlotStartAt.value = null
  void loadSlots(false)
}

function selectDate(key: string) {
  if (key === selectedDateKey.value) {
    return
  }
  selectedDateKey.value = key
  selectedSlotStartAt.value = null
}

function selectSlot(startAt: string) {
  selectedSlotStartAt.value = startAt
}

onMounted(() => {
  todayKey.value = moscowDateKey(new Date())
  void loadEventTypes()
})

// Удерживаем фокус в панели выбора, когда Тип события оказался неизвестен.
async function focusFirstEventType() {
  await nextTick()
  const button = document.querySelector<HTMLButtonElement>('[data-event-type]')
  button?.focus()
}
</script>

<template>
  <section
    class="booking-page"
    aria-labelledby="booking-title"
  >
    <header class="booking-page__header">
      <h1 id="booking-title">
        Запись на звонок
      </h1>
      <p class="booking-page__description">
        Выберите Тип события, дату и Слот. Время указано московское
        (<span class="booking-page__timezone">Europe/Moscow</span>).
      </p>
    </header>

    <div class="booking-page__layout">
      <section
        class="booking-panel"
        aria-labelledby="event-types-panel-title"
      >
        <h2 id="event-types-panel-title">
          Тип события
        </h2>

        <template v-if="eventTypesLoading">
          <p
            class="booking-panel__status"
            role="status"
          >
            Загрузка Типов событий…
          </p>
          <div
            class="booking-skeleton"
            aria-hidden="true"
          >
            <div
              v-for="index in 3"
              :key="index"
              class="booking-skeleton__card"
            />
          </div>
        </template>

        <div
          v-else-if="eventTypesError && !eventTypesLoaded"
          class="booking-panel__state booking-panel__state--error"
          role="alert"
        >
          <p>Не удалось загрузить Типы событий. Попробуйте ещё раз.</p>
          <button
            type="button"
            class="booking-button booking-button--secondary"
            @click="retryEventTypes"
          >
            Повторить
          </button>
        </div>

        <p
          v-else-if="eventTypes.length === 0"
          class="booking-panel__state"
        >
          Типы событий ещё не созданы. Создайте Тип события на странице
          <RouterLink
            class="booking-panel__link"
            to="/event-types"
          >
            «Типы событий»
          </RouterLink>.
        </p>

        <ul
          v-else
          class="event-type-options"
          aria-label="Типы событий"
        >
          <li
            v-for="eventType in eventTypes"
            :key="eventType.id"
          >
            <button
              type="button"
              class="event-type-option"
              :class="{ 'event-type-option--selected': eventType.id === selectedEventTypeId }"
              :data-event-type="eventType.id"
              :aria-pressed="eventType.id === selectedEventTypeId"
              @click="selectEventType(eventType.id)"
            >
              <span class="event-type-option__name">{{ eventType.name }}</span>
              <span class="event-type-option__duration">
                {{ formatDuration(eventType.durationMinutes) }}
              </span>
              <span
                v-if="eventType.description !== null && eventType.description !== ''"
                class="event-type-option__description"
              >
                {{ eventType.description }}
              </span>
            </button>
          </li>
        </ul>
      </section>

      <section
        class="booking-panel"
        aria-labelledby="calendar-panel-title"
      >
        <h2 id="calendar-panel-title">
          Дата
        </h2>

        <div
          v-if="eventTypesLoading"
          class="booking-calendar booking-calendar--skeleton"
          aria-hidden="true"
        >
          <div
            v-for="index in 14"
            :key="index"
            class="booking-skeleton__day"
          />
        </div>

        <p
          v-else-if="eventTypesError && !eventTypesLoaded"
          class="booking-panel__state"
        >
          Календарь появится после загрузки Типов событий.
        </p>

        <p
          v-else-if="eventTypes.length === 0"
          class="booking-panel__state"
        >
          Календарь появится, когда появится хотя бы один Тип события.
        </p>

        <template v-else>
          <p class="booking-calendar__hint">
            Ближайшие 14 московских дат
          </p>
          <div
            class="booking-calendar"
            role="group"
            aria-label="Даты Окна записи"
          >
            <button
              v-for="day in calendarDays"
              :key="day.key"
              type="button"
              class="calendar-day"
              :class="{
                'calendar-day--selected': day.key === selectedDateKey,
                'calendar-day--weekend': day.isWeekend,
                'calendar-day--disabled': day.slotCount === 0,
              }"
              :data-date="day.key"
              :disabled="day.slotCount === 0"
              :aria-pressed="day.key === selectedDateKey"
              :aria-label="`${formatLongDate(day.key)}, ${day.slotCount === 0 ? 'нет свободных Слотов' : 'есть свободные Слоты'}`"
              @click="selectDate(day.key)"
            >
              <span class="calendar-day__weekday">{{ weekdayNames[day.weekday] }}</span>
              <span class="calendar-day__number">{{ day.day }}</span>
              <span class="calendar-day__month">{{ day.month }}</span>
            </button>
          </div>

          <p
            v-if="slotsLoaded && slots.length === 0"
            class="booking-panel__state booking-panel__state--empty"
            role="status"
          >
            В ближайшие 14 дней нет свободных Слотов. Обновите список или
            выберите другой Тип события.
          </p>
        </template>
      </section>

      <section
        class="booking-panel"
        aria-labelledby="slots-panel-title"
      >
        <div class="booking-panel__heading">
          <h2 id="slots-panel-title">
            Слоты
          </h2>
          <button
            v-if="slotsLoaded && selectedEventType !== null"
            type="button"
            class="booking-button booking-button--secondary booking-button--small"
            :disabled="slotsLoading"
            @click="refreshSlots"
          >
            {{ slotsLoading ? 'Обновление…' : 'Обновить' }}
          </button>
        </div>

        <dl
          v-if="selectedEventType !== null"
          class="booking-summary"
          aria-live="polite"
        >
          <div class="booking-summary__row">
            <dt>Тип события</dt>
            <dd>{{ selectedEventType.name }}</dd>
          </div>
          <div class="booking-summary__row">
            <dt>Дата</dt>
            <dd>{{ summaryDate }}</dd>
          </div>
          <div class="booking-summary__row">
            <dt>Время</dt>
            <dd>{{ summaryTime }}</dd>
          </div>
        </dl>

        <template v-if="eventTypesLoading">
          <div
            class="booking-skeleton"
            aria-hidden="true"
          >
            <div
              v-for="index in 3"
              :key="index"
              class="booking-skeleton__slot"
            />
          </div>
        </template>

        <div
          v-else-if="eventTypeNotFound"
          class="booking-panel__state booking-panel__state--error"
          role="alert"
        >
          <p>Тип события не найден.</p>
          <button
            type="button"
            class="booking-button booking-button--secondary"
            @click="focusFirstEventType"
          >
            Выбрать другой Тип события
          </button>
        </div>

        <div
          v-else-if="slotsError"
          class="booking-panel__state booking-panel__state--error"
          role="alert"
        >
          <p>Не удалось загрузить Слоты. Попробуйте ещё раз.</p>
          <button
            type="button"
            class="booking-button booking-button--secondary"
            @click="refreshSlots"
          >
            Повторить
          </button>
        </div>

        <template v-else-if="slotsLoading">
          <p
            class="booking-panel__status"
            role="status"
          >
            Загрузка Слотов…
          </p>
          <div
            class="slots-grid"
            aria-hidden="true"
          >
            <div
              v-for="index in 4"
              :key="index"
              class="booking-skeleton__slot"
            />
          </div>
        </template>

        <p
          v-else-if="selectedEventType === null"
          class="booking-panel__state"
        >
          Выберите Тип события, чтобы увидеть свободные Слоты.
        </p>

        <template v-else-if="slotsLoaded && slots.length === 0">
          <p class="booking-panel__state booking-panel__state--empty">
            У выбранного Типа события нет свободных Слотов в ближайшие 14 дней.
            Обновите список или выберите другой Тип события.
          </p>
          <button
            type="button"
            class="booking-button booking-button--primary"
            :disabled="slotsLoading"
            @click="refreshSlots"
          >
            Обновить список
          </button>
        </template>

        <template v-else-if="selectedDateDays !== null">
          <p
            class="booking-slots__subtitle"
            aria-live="polite"
          >
            {{ formatLongDate(selectedDateDays.key) }}
          </p>

          <div
            v-if="selectedDateSlots.length === 0"
            class="booking-panel__state booking-panel__state--empty"
          >
            На эту дату нет свободных Слотов. Выберите другой день или
            обновите список.
          </div>

          <div
            v-else
            class="slots-grid"
            role="group"
            aria-label="Свободные Слоты"
          >
            <button
              v-for="slot in selectedDateSlots"
              :key="slot.startAt"
              type="button"
              class="slot-button"
              :class="{ 'slot-button--selected': slot.startAt === selectedSlotStartAt }"
              :data-start-at="slot.startAt"
              :aria-pressed="slot.startAt === selectedSlotStartAt"
              @click="selectSlot(slot.startAt)"
            >
              {{ formatMoscowTime(slot.startAt) }}–{{ formatMoscowTime(slot.endAt) }}
            </button>
          </div>

          <p
            v-if="selectedSlotStartAt === null"
            class="booking-slots__hint"
            role="status"
          >
            Выберите Слот.
          </p>
        </template>

        <p
          v-else
          class="booking-panel__state"
        >
          Выберите дату в календаре.
        </p>
      </section>
    </div>
  </section>
</template>

<style scoped>
.booking-page {
  width: 100%;
  max-width: var(--content-width);
  margin: 0 auto;
  padding: 3rem 1.5rem;
}

.booking-page__header {
  margin-bottom: 2rem;
}

.booking-page__header h1 {
  margin: 0;
  font-size: 2.5rem;
  line-height: 1.15;
  letter-spacing: -0.025em;
}

.booking-page__description {
  max-width: 48rem;
  margin: 0.75rem 0 0;
  color: var(--color-muted);
  font-size: 1.0625rem;
  line-height: 1.6;
}

.booking-page__timezone {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.9375rem;
}

.booking-page__layout {
  display: grid;
  grid-template-columns:
    minmax(0, 1.05fr)
    minmax(0, 0.95fr)
    minmax(0, 1.1fr);
  gap: 1.5rem;
  align-items: start;
}

.booking-panel {
  min-width: 0;
  padding: 1.5rem;
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.875rem;
  box-shadow: 0 1px 2px rgb(15 23 42 / 5%);
}

.booking-panel h2 {
  margin: 0 0 1rem;
  font-size: 1.25rem;
  line-height: 1.3;
}

.booking-panel__heading {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem 1rem;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 1rem;
}

.booking-panel__heading h2 {
  margin: 0;
}

.booking-panel__status {
  margin: 0 0 1rem;
  color: var(--color-muted);
  font-size: 0.9375rem;
}

.booking-panel__state {
  padding: 1rem;
  margin: 0;
  color: var(--color-muted);
  font-size: 0.9375rem;
  line-height: 1.55;
  overflow-wrap: anywhere;
  background: rgb(248 250 252 / 80%);
  border: 1px solid var(--color-border);
  border-radius: 0.75rem;
}

.booking-panel__state--error {
  display: grid;
  gap: 0.75rem;
  justify-items: start;
  color: var(--color-text);
  background: #fff7f4;
  border-color: #f3b7a4;
}

.booking-panel__state--error p {
  margin: 0;
}

.booking-panel__state--empty {
  margin-bottom: 0.75rem;
}

.booking-panel__link {
  color: var(--color-accent-hover);
  font-weight: 650;
}

.booking-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 2.75rem;
  padding: 0.625rem 1rem;
  font: inherit;
  font-size: 0.9375rem;
  font-weight: 650;
  cursor: pointer;
  border: 1px solid transparent;
  border-radius: 0.625rem;
  transition:
    background-color 120ms ease,
    border-color 120ms ease;
}

.booking-button:disabled {
  cursor: not-allowed;
  opacity: 0.65;
}

.booking-button--primary {
  color: #fff;
  background: var(--color-accent);
}

.booking-button--primary:hover:not(:disabled) {
  background: var(--color-accent-hover);
}

.booking-button--secondary {
  color: var(--color-text);
  background: #fff;
  border-color: var(--color-border);
}

.booking-button--secondary:hover:not(:disabled) {
  background: var(--color-subtle);
}

.booking-button--small {
  min-height: 2.25rem;
  padding: 0.375rem 0.75rem;
  font-size: 0.875rem;
}

.event-type-options {
  display: grid;
  gap: 0.75rem;
  padding: 0;
  margin: 0;
  list-style: none;
}

.event-type-option {
  display: grid;
  gap: 0.375rem;
  width: 100%;
  min-height: 2.75rem;
  padding: 0.875rem 1rem;
  font: inherit;
  text-align: left;
  cursor: pointer;
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.75rem;
  transition:
    border-color 120ms ease,
    background-color 120ms ease;
}

.event-type-option:hover {
  background: var(--color-subtle);
}

.event-type-option--selected {
  background: #fff7f0;
  border-color: var(--color-accent);
  box-shadow: inset 0 0 0 1px var(--color-accent);
}

.event-type-option__name {
  font-size: 1rem;
  font-weight: 650;
  overflow-wrap: anywhere;
}

.event-type-option__duration {
  color: var(--color-muted);
  font-size: 0.8125rem;
  font-weight: 600;
}

.event-type-option__description {
  color: var(--color-muted);
  font-size: 0.875rem;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.booking-calendar__hint {
  margin: 0 0 0.75rem;
  color: var(--color-muted);
  font-size: 0.8125rem;
}

.booking-calendar {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 0.375rem;
}

.calendar-day {
  display: grid;
  gap: 0.0625rem;
  justify-items: center;
  min-width: 0;
  min-height: 2.75rem;
  padding: 0.375rem 0.125rem;
  font: inherit;
  color: var(--color-text);
  cursor: pointer;
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.5rem;
  transition:
    border-color 120ms ease,
    background-color 120ms ease;
}

.calendar-day:hover:not(:disabled) {
  background: var(--color-subtle);
}

.calendar-day--weekend {
  color: var(--color-muted);
}

.calendar-day--selected {
  background: #fff7f0;
  border-color: var(--color-accent);
  box-shadow: inset 0 0 0 1px var(--color-accent);
}

.calendar-day--disabled {
  color: var(--color-muted);
  cursor: not-allowed;
  background: var(--color-subtle);
  opacity: 0.55;
}

.calendar-day__weekday {
  font-size: 0.6875rem;
  text-transform: uppercase;
}

.calendar-day__number {
  font-size: 0.9375rem;
  font-weight: 700;
  line-height: 1.2;
}

.calendar-day__month {
  font-size: 0.625rem;
  line-height: 1.2;
}

.booking-summary {
  display: grid;
  gap: 0.5rem;
  padding: 0.875rem 1rem;
  margin: 0 0 1rem;
  background: var(--color-subtle);
  border-radius: 0.75rem;
}

.booking-summary__row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 0.5rem;
  align-items: baseline;
  justify-content: space-between;
}

.booking-summary dt {
  color: var(--color-muted);
  font-size: 0.8125rem;
}

.booking-summary dd {
  margin: 0;
  font-size: 0.875rem;
  font-weight: 650;
  text-align: right;
  overflow-wrap: anywhere;
}

.booking-slots__subtitle {
  margin: 0 0 0.75rem;
  font-size: 0.9375rem;
  font-weight: 650;
}

.booking-slots__hint {
  margin: 0.75rem 0 0;
  color: var(--color-muted);
  font-size: 0.875rem;
}

.slots-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(6.5rem, 1fr));
  gap: 0.5rem;
}

.slot-button {
  min-height: 2.75rem;
  padding: 0.5rem 0.625rem;
  font: inherit;
  font-size: 0.9375rem;
  font-weight: 650;
  color: var(--color-text);
  cursor: pointer;
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.625rem;
  transition:
    border-color 120ms ease,
    background-color 120ms ease;
}

.slot-button:hover {
  background: var(--color-subtle);
}

.slot-button--selected {
  background: #fff7f0;
  border-color: var(--color-accent);
  box-shadow: inset 0 0 0 1px var(--color-accent);
}

.booking-skeleton {
  display: grid;
  gap: 0.75rem;
}

.booking-skeleton__card {
  min-height: 4.5rem;
  background: linear-gradient(
    90deg,
    var(--color-subtle) 0%,
    #e5eaef 50%,
    var(--color-subtle) 100%
  );
  background-size: 200% 100%;
  border-radius: 0.75rem;
  animation: booking-shimmer 1.4s linear infinite;
}

.booking-calendar--skeleton {
  gap: 0.375rem;
}

.booking-skeleton__day {
  min-height: 2.75rem;
  background: linear-gradient(
    90deg,
    var(--color-subtle) 0%,
    #e5eaef 50%,
    var(--color-subtle) 100%
  );
  background-size: 200% 100%;
  border-radius: 0.5rem;
  animation: booking-shimmer 1.4s linear infinite;
}

.booking-skeleton__slot {
  min-height: 2.75rem;
  background: linear-gradient(
    90deg,
    var(--color-subtle) 0%,
    #e5eaef 50%,
    var(--color-subtle) 100%
  );
  background-size: 200% 100%;
  border-radius: 0.625rem;
  animation: booking-shimmer 1.4s linear infinite;
}

@keyframes booking-shimmer {
  from {
    background-position: 200% 0;
  }

  to {
    background-position: -200% 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .booking-skeleton__card,
  .booking-skeleton__day,
  .booking-skeleton__slot {
    animation: none;
  }
}

@media (max-width: 64rem) {
  .booking-page__layout {
    grid-template-columns:
      minmax(0, 1fr)
      minmax(0, 1fr);
  }

  .booking-page__layout .booking-panel:last-child {
    grid-column: 1 / -1;
  }
}

@media (max-width: 48rem) {
  .booking-page {
    padding: 2rem 1rem;
  }

  .booking-page__header {
    margin-bottom: 1.5rem;
  }

  .booking-page__header h1 {
    font-size: 2rem;
  }

  .booking-page__layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
  }

  .booking-page__layout .booking-panel:last-child {
    grid-column: auto;
  }

  .booking-panel {
    padding: 1.25rem 1rem;
  }

  .calendar-day {
    min-height: 3rem;
  }
}
</style>
