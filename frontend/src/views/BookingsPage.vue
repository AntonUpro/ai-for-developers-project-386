<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { listBookings, type Booking } from '../api'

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

interface BookingGroup {
  key: string
  label: string
  bookings: Booking[]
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

const bookings = ref<Booking[]>([])
const loading = ref(false)
const refreshing = ref(false)
const loaded = ref(false)
const hasError = ref(false)

const groups = computed<BookingGroup[]>(() => {
  const sorted = [...bookings.value].sort(
    (a, b) => new Date(a.startAt).getTime() - new Date(b.startAt).getTime(),
  )

  const buckets = new Map<string, Booking[]>()
  for (const booking of sorted) {
    const key = moscowDateKey(new Date(booking.startAt))
    const bucket = buckets.get(key)
    if (bucket === undefined) {
      buckets.set(key, [booking])
    } else {
      bucket.push(booking)
    }
  }

  return [...buckets.entries()].map(([key, items]) => ({
    key,
    label: formatLongDate(key),
    bookings: items,
  }))
})

async function loadBookings(initial: boolean) {
  if (initial) {
    loading.value = true
  } else {
    refreshing.value = true
  }

  try {
    const result = await listBookings()
    if (result.error !== undefined || result.data === undefined) {
      hasError.value = true
      return
    }
    bookings.value = result.data
    loaded.value = true
    hasError.value = false
  } catch {
    hasError.value = true
  } finally {
    if (initial) {
      loading.value = false
    } else {
      refreshing.value = false
    }
  }
}

function refresh() {
  if (refreshing.value || loading.value) {
    return
  }
  void loadBookings(false)
}

function retry() {
  if (loading.value || refreshing.value) {
    return
  }
  void loadBookings(!loaded.value)
}

onMounted(() => {
  void loadBookings(true)
})
</script>

<template>
  <section
    class="bookings-page"
    aria-labelledby="bookings-title"
    :aria-busy="loading || refreshing"
  >
    <header class="bookings-page__header">
      <div>
        <h1 id="bookings-title">
          Предстоящие бронирования
        </h1>
        <p class="bookings-page__description">
          Все предстоящие звонки Гостей в одном хронологическом списке.
        </p>
        <p class="bookings-page__timezone">
          Московское время (Europe/Moscow)
        </p>
      </div>
      <button
        v-if="loaded"
        type="button"
        class="bookings-page__button bookings-page__button--secondary"
        :disabled="refreshing"
        @click="refresh"
      >
        {{ refreshing ? 'Обновление…' : 'Обновить' }}
      </button>
    </header>

    <div class="bookings-page__list">
      <template v-if="loading">
        <p
          class="bookings-page__status"
          role="status"
        >
          Загрузка Бронирований…
        </p>
        <div
          class="bookings-page__skeleton"
          aria-hidden="true"
        >
          <div
            v-for="index in 3"
            :key="index"
            class="booking-card booking-card--skeleton"
          >
            <span class="skeleton-line skeleton-line--title" />
            <span class="skeleton-line skeleton-line--short" />
            <span class="skeleton-line" />
          </div>
        </div>
      </template>

      <div
        v-else-if="!loaded && hasError"
        class="bookings-page__state bookings-page__state--error"
        role="alert"
      >
        <p>Не удалось загрузить Бронирования. Попробуйте ещё раз.</p>
        <button
          type="button"
          class="bookings-page__button bookings-page__button--primary"
          @click="retry"
        >
          Повторить
        </button>
      </div>

      <template v-else-if="loaded">
        <p
          v-if="refreshing"
          class="bookings-page__status"
          role="status"
        >
          Обновление списка…
        </p>

        <div
          v-if="hasError"
          class="bookings-page__error-banner"
          role="alert"
        >
          <p>Не удалось обновить Бронирования. Попробуйте ещё раз.</p>
          <button
            type="button"
            class="bookings-page__button bookings-page__button--secondary"
            :disabled="refreshing"
            @click="refresh"
          >
            Повторить
          </button>
        </div>

        <div
          v-if="groups.length === 0"
          class="bookings-page__state"
        >
          <p>Предстоящих бронирований нет</p>
        </div>

        <div
          v-else
          class="bookings-list"
          aria-label="Список предстоящих Бронирований"
        >
          <section
            v-for="group in groups"
            :key="group.key"
            class="bookings-group"
          >
            <h2 class="bookings-group__title">
              {{ group.label }}
            </h2>
            <ul class="bookings-group__list">
              <li
                v-for="booking in group.bookings"
                :key="booking.id"
                class="booking-card"
              >
                <div class="booking-card__heading">
                  <h3>{{ booking.eventType.name }}</h3>
                  <span class="booking-card__time">
                    {{ formatMoscowTime(booking.startAt) }}–{{ formatMoscowTime(booking.endAt) }}
                  </span>
                </div>
                <p class="booking-card__duration">
                  {{ formatDuration(booking.eventType.durationMinutes) }}
                </p>
                <dl class="booking-card__meta">
                  <div class="booking-card__row">
                    <dt>Гость</dt>
                    <dd>{{ booking.guestName }}</dd>
                  </div>
                  <div class="booking-card__row">
                    <dt>Email</dt>
                    <dd>
                      <a
                        class="booking-card__email"
                        :href="`mailto:${booking.guestEmail}`"
                      >
                        {{ booking.guestEmail }}
                      </a>
                    </dd>
                  </div>
                </dl>
              </li>
            </ul>
          </section>
        </div>
      </template>
    </div>
  </section>
</template>

<style scoped>
.bookings-page {
  width: 100%;
  max-width: 52rem;
  margin: 0 auto;
  padding: 3rem 1.5rem;
}

.bookings-page__header {
  display: flex;
  gap: 1.5rem;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 2rem;
}

.bookings-page__header h1 {
  margin: 0;
  font-size: 2.5rem;
  line-height: 1.15;
  letter-spacing: -0.025em;
}

.bookings-page__description {
  max-width: 42rem;
  margin: 0.75rem 0 0;
  color: var(--color-muted);
  font-size: 1.0625rem;
  line-height: 1.6;
}

.bookings-page__timezone {
  margin: 0.5rem 0 0;
  color: var(--color-muted);
  font-size: 0.875rem;
  font-weight: 600;
}

.bookings-page__list {
  min-width: 0;
}

.bookings-page__button {
  display: inline-flex;
  flex-shrink: 0;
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

.bookings-page__button:disabled {
  cursor: not-allowed;
  opacity: 0.65;
}

.bookings-page__button--primary {
  color: #fff;
  background: var(--color-accent);
}

.bookings-page__button--primary:hover:not(:disabled) {
  background: var(--color-accent-hover);
}

.bookings-page__button--secondary {
  color: var(--color-text);
  background: #fff;
  border-color: var(--color-border);
}

.bookings-page__button--secondary:hover:not(:disabled) {
  background: var(--color-subtle);
}

.bookings-page__status {
  margin: 0 0 1rem;
  color: var(--color-muted);
  font-size: 0.9375rem;
}

.bookings-page__skeleton {
  display: grid;
  gap: 1rem;
}

.bookings-list {
  display: grid;
  gap: 1.75rem;
}

.bookings-group {
  min-width: 0;
}

.bookings-group__title {
  margin: 0 0 0.75rem;
  color: var(--color-muted);
  font-size: 0.9375rem;
  font-weight: 700;
  letter-spacing: 0.01em;
  text-transform: capitalize;
}

.bookings-group__list {
  display: grid;
  gap: 0.75rem;
  padding: 0;
  margin: 0;
  list-style: none;
}

.booking-card {
  padding: 1.25rem 1.5rem;
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.875rem;
  box-shadow: 0 1px 2px rgb(15 23 42 / 5%);
}

.booking-card__heading {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem 1rem;
  align-items: baseline;
  justify-content: space-between;
}

.booking-card__heading h3 {
  margin: 0;
  font-size: 1.125rem;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.booking-card__time {
  flex-shrink: 0;
  font-size: 1rem;
  font-weight: 700;
}

.booking-card__duration {
  margin: 0.25rem 0 0;
  color: var(--color-muted);
  font-size: 0.875rem;
  font-weight: 600;
}

.booking-card__meta {
  display: grid;
  gap: 0.375rem;
  padding-top: 0.75rem;
  margin: 0.875rem 0 0;
  border-top: 1px solid var(--color-border);
}

.booking-card__row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 0.75rem;
  align-items: baseline;
  justify-content: space-between;
}

.booking-card__row dt {
  color: var(--color-muted);
  font-size: 0.8125rem;
}

.booking-card__row dd {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 600;
  text-align: right;
  overflow-wrap: anywhere;
}

.booking-card__email {
  color: var(--color-accent-hover);
  font-weight: 650;
  text-decoration: underline;
  text-underline-offset: 0.15em;
}

.bookings-page__state {
  padding: 1.5rem;
  color: var(--color-muted);
  background: rgb(255 255 255 / 75%);
  border: 1px solid var(--color-border);
  border-radius: 0.875rem;
}

.bookings-page__state p {
  margin: 0;
  font-size: 1rem;
  line-height: 1.6;
}

.bookings-page__state--error {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  align-items: center;
  justify-content: space-between;
  color: var(--color-text);
  background: #fff7f4;
  border-color: #f3b7a4;
}

.bookings-page__error-banner {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  align-items: center;
  justify-content: space-between;
  padding: 1rem 1.25rem;
  margin-bottom: 1rem;
  color: var(--color-text);
  background: #fff7f4;
  border: 1px solid #f3b7a4;
  border-radius: 0.75rem;
}

.bookings-page__error-banner p {
  margin: 0;
  font-size: 0.9375rem;
  line-height: 1.5;
}

.booking-card--skeleton {
  display: grid;
  gap: 0.75rem;
  min-height: 9rem;
}

.skeleton-line {
  display: block;
  width: 100%;
  height: 0.875rem;
  background: linear-gradient(
    90deg,
    var(--color-subtle) 0%,
    #e5eaef 50%,
    var(--color-subtle) 100%
  );
  background-size: 200% 100%;
  border-radius: 9999px;
  animation: bookings-shimmer 1.4s linear infinite;
}

.skeleton-line--title {
  width: 55%;
  height: 1.125rem;
}

.skeleton-line--short {
  width: 32%;
}

@keyframes bookings-shimmer {
  from {
    background-position: 200% 0;
  }

  to {
    background-position: -200% 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .skeleton-line {
    animation: none;
  }
}

@media (max-width: 48rem) {
  .bookings-page {
    padding: 2rem 1rem;
  }

  .bookings-page__header {
    flex-direction: column;
    gap: 1rem;
    margin-bottom: 1.5rem;
  }

  .bookings-page__header h1 {
    font-size: 2rem;
  }

  .booking-card {
    padding: 1.125rem 1.25rem;
  }
}
</style>
