<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import {
  createEventType,
  listEventTypes,
  type CreateEventTypeError,
  type EventType,
} from '../api'

type FieldName = 'id' | 'name' | 'description' | 'durationMinutes'

const fieldNames: FieldName[] = ['id', 'name', 'description', 'durationMinutes']
const createErrorMessage = 'Не удалось создать Тип события. Попробуйте ещё раз.'

const eventTypes = ref<EventType[]>([])
const loaded = ref(false)
const loading = ref(false)
const refreshing = ref(false)
const hasError = ref(false)

const form = reactive<Record<FieldName, string>>({
  id: '',
  name: '',
  description: '',
  durationMinutes: '',
})
const submitted = ref(false)
const submitting = ref(false)
const clientErrors = reactive<Record<FieldName, string>>({
  id: '',
  name: '',
  description: '',
  durationMinutes: '',
})
const serverErrors = reactive<Record<FieldName, string>>({
  id: '',
  name: '',
  description: '',
  durationMinutes: '',
})
const formError = ref('')
const successMessage = ref('')
const successRef = ref<HTMLElement | null>(null)

const displayErrors = computed<Record<FieldName, string>>(() => ({
  id: serverErrors.id || clientErrors.id,
  name: serverErrors.name || clientErrors.name,
  description: serverErrors.description || clientErrors.description,
  durationMinutes: serverErrors.durationMinutes || clientErrors.durationMinutes,
}))

async function loadEventTypes(initial: boolean) {
  if (initial) {
    loading.value = true
  } else {
    refreshing.value = true
  }

  try {
    const result = await listEventTypes()
    if (result.error !== undefined || result.data === undefined) {
      hasError.value = true
      return
    }
    eventTypes.value = result.data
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
  void loadEventTypes(false)
}

function retry() {
  if (loading.value || refreshing.value) {
    return
  }
  void loadEventTypes(!loaded.value)
}

function charLength(value: string): number {
  return Array.from(value).length
}

function validateForm(): Record<FieldName, string> {
  const errors: Record<FieldName, string> = {
    id: '',
    name: '',
    description: '',
    durationMinutes: '',
  }

  if (form.id === '') {
    errors.id = 'Укажите id.'
  } else if (charLength(form.id) > 64) {
    errors.id = 'id должен содержать не больше 64 символов.'
  } else if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(form.id)) {
    errors.id = 'id может содержать только строчные латинские буквы, цифры и одиночные дефисы.'
  }

  const name = form.name.trim()
  if (name === '') {
    errors.name = 'Укажите название.'
  } else if (charLength(name) > 100) {
    errors.name = 'Название должно содержать не больше 100 символов.'
  }

  const description = form.description.trim()
  if (charLength(description) > 1000) {
    errors.description = 'Описание должно содержать не больше 1000 символов.'
  }

  const durationRaw = String(form.durationMinutes).trim()
  if (durationRaw === '') {
    errors.durationMinutes = 'Укажите длительность.'
  } else {
    const duration = Number(durationRaw)
    if (!Number.isInteger(duration) || duration < 5 || duration > 480) {
      errors.durationMinutes = 'Длительность должна быть целым числом от 5 до 480 минут.'
    } else if (duration % 5 !== 0) {
      errors.durationMinutes = 'Длительность должна быть кратна 5 минутам.'
    }
  }

  return errors
}

function revalidateField(field: FieldName) {
  serverErrors[field] = ''
  if (!submitted.value) {
    return
  }
  const errors = validateForm()
  for (const name of fieldNames) {
    clientErrors[name] = errors[name]
  }
}

watch(() => form.id, () => revalidateField('id'))
watch(() => form.name, () => revalidateField('name'))
watch(() => form.description, () => revalidateField('description'))
watch(() => form.durationMinutes, () => revalidateField('durationMinutes'))

function isFieldName(value: string): value is FieldName {
  return (fieldNames as string[]).includes(value)
}

function handleServerError(error: CreateEventTypeError | undefined) {
  if (error === undefined) {
    formError.value = createErrorMessage
    return
  }
  if (error.code === 'VALIDATION_ERROR') {
    let mapped = false
    for (const fieldError of error.fieldErrors ?? []) {
      if (isFieldName(fieldError.field)) {
        serverErrors[fieldError.field] = fieldError.message
        mapped = true
      }
    }
    if (!mapped) {
      formError.value = error.message || createErrorMessage
    }
    return
  }
  if (error.code === 'EVENT_TYPE_EXISTS') {
    serverErrors.id = error.message || 'Тип события с таким id уже существует.'
    return
  }
  formError.value = createErrorMessage
}

function compareEventTypes(a: EventType, b: EventType): number {
  const byName = a.name.localeCompare(b.name, 'ru')
  if (byName !== 0) {
    return byName
  }
  return a.id.localeCompare(b.id)
}

function insertEventType(created: EventType) {
  const next = eventTypes.value.filter((item) => item.id !== created.id)
  next.push(created)
  next.sort(compareEventTypes)
  eventTypes.value = next
  loaded.value = true
  hasError.value = false
}

function resetForm() {
  for (const name of fieldNames) {
    form[name] = ''
    clientErrors[name] = ''
    serverErrors[name] = ''
  }
  submitted.value = false
  formError.value = ''
}

async function submit() {
  if (submitting.value) {
    return
  }

  submitted.value = true
  formError.value = ''
  successMessage.value = ''

  const errors = validateForm()
  for (const name of fieldNames) {
    clientErrors[name] = errors[name]
    serverErrors[name] = ''
  }
  if (fieldNames.some((name) => errors[name] !== '')) {
    return
  }

  const description = form.description.trim()
  submitting.value = true
  try {
    const result = await createEventType({
      body: {
        id: form.id,
        name: form.name,
        description: description === '' ? null : description,
        durationMinutes: Number(String(form.durationMinutes).trim()),
      },
    })

    if (result.error !== undefined || result.data === undefined) {
      handleServerError(result.error)
      return
    }

    insertEventType(result.data)
    resetForm()
    successMessage.value = 'Тип события создан'
    await nextTick()
    successRef.value?.focus()
  } catch {
    formError.value = createErrorMessage
  } finally {
    submitting.value = false
  }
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

onMounted(() => {
  void loadEventTypes(true)
})
</script>

<template>
  <section
    class="event-types-page"
    aria-labelledby="event-types-title"
    :aria-busy="loading || refreshing"
  >
    <header class="event-types-page__header">
      <div>
        <h1 id="event-types-title">
          Типы событий
        </h1>
        <p class="event-types-page__description">
          Шаблоны звонков, которые Гость может выбрать при записи.
        </p>
      </div>
      <button
        v-if="loaded"
        type="button"
        class="event-types-page__button event-types-page__button--secondary"
        :disabled="refreshing"
        @click="refresh"
      >
        {{ refreshing ? 'Обновление…' : 'Обновить' }}
      </button>
    </header>

    <div class="event-types-page__layout">
      <section
        class="create-card"
        aria-labelledby="create-event-type-title"
      >
        <h2 id="create-event-type-title">
          Новый Тип события
        </h2>

        <form
          class="create-form"
          novalidate
          @submit.prevent="submit"
        >
          <div class="form-field">
            <label
              class="form-field__label"
              for="event-type-id"
            >
              id
            </label>
            <input
              id="event-type-id"
              v-model="form.id"
              class="form-field__input"
              type="text"
              name="id"
              autocomplete="off"
              placeholder="consultation-30"
              :disabled="submitting"
              :aria-invalid="displayErrors.id !== ''"
              :aria-describedby="displayErrors.id !== '' ? 'event-type-id-hint event-type-id-error' : 'event-type-id-hint'"
            >
            <p
              id="event-type-id-hint"
              class="form-field__hint"
            >
              Строчные латинские буквы, цифры и одиночные дефисы, от 1 до 64 символов.
            </p>
            <p
              v-if="displayErrors.id !== ''"
              id="event-type-id-error"
              class="form-field__error"
            >
              {{ displayErrors.id }}
            </p>
          </div>

          <div class="form-field">
            <label
              class="form-field__label"
              for="event-type-name"
            >
              Название
            </label>
            <input
              id="event-type-name"
              v-model="form.name"
              class="form-field__input"
              type="text"
              name="name"
              autocomplete="off"
              :disabled="submitting"
              :aria-invalid="displayErrors.name !== ''"
              :aria-describedby="displayErrors.name !== '' ? 'event-type-name-error' : undefined"
            >
            <p
              v-if="displayErrors.name !== ''"
              id="event-type-name-error"
              class="form-field__error"
            >
              {{ displayErrors.name }}
            </p>
          </div>

          <div class="form-field">
            <label
              class="form-field__label"
              for="event-type-description"
            >
              Описание
            </label>
            <textarea
              id="event-type-description"
              v-model="form.description"
              class="form-field__input form-field__input--textarea"
              name="description"
              rows="4"
              :disabled="submitting"
              :aria-invalid="displayErrors.description !== ''"
              :aria-describedby="displayErrors.description !== '' ? 'event-type-description-error' : undefined"
            />
            <p
              v-if="displayErrors.description !== ''"
              id="event-type-description-error"
              class="form-field__error"
            >
              {{ displayErrors.description }}
            </p>
          </div>

          <div class="form-field">
            <label
              class="form-field__label"
              for="event-type-duration"
            >
              Длительность, минут
            </label>
            <input
              id="event-type-duration"
              v-model="form.durationMinutes"
              class="form-field__input"
              type="number"
              name="durationMinutes"
              min="5"
              max="480"
              step="5"
              inputmode="numeric"
              :disabled="submitting"
              :aria-invalid="displayErrors.durationMinutes !== ''"
              :aria-describedby="displayErrors.durationMinutes !== '' ? 'event-type-duration-error' : undefined"
            >
            <p
              v-if="displayErrors.durationMinutes !== ''"
              id="event-type-duration-error"
              class="form-field__error"
            >
              {{ displayErrors.durationMinutes }}
            </p>
          </div>

          <p
            v-if="formError !== ''"
            class="create-form__error"
            role="alert"
          >
            {{ formError }}
          </p>

          <button
            type="submit"
            class="event-types-page__button event-types-page__button--primary create-form__submit"
            :disabled="submitting"
          >
            {{ submitting ? 'Создание…' : 'Создать Тип события' }}
          </button>
        </form>

        <p
          v-if="successMessage !== ''"
          ref="successRef"
          class="create-card__success"
          role="status"
          tabindex="-1"
        >
          {{ successMessage }}
        </p>
      </section>

      <div class="event-types-page__list">
        <template v-if="loading">
          <p
            class="event-types-page__status"
            role="status"
          >
            Загрузка Типов событий…
          </p>
          <div
            class="event-types-page__skeleton"
            aria-hidden="true"
          >
            <div
              v-for="index in 2"
              :key="index"
              class="event-type-card event-type-card--skeleton"
            >
              <span class="skeleton-line skeleton-line--title" />
              <span class="skeleton-line skeleton-line--short" />
              <span class="skeleton-line" />
            </div>
          </div>
        </template>

        <div
          v-else-if="!loaded && hasError"
          class="event-types-page__state event-types-page__state--error"
          role="alert"
        >
          <p>Не удалось загрузить Типы событий. Попробуйте ещё раз.</p>
          <button
            type="button"
            class="event-types-page__button event-types-page__button--primary"
            @click="retry"
          >
            Повторить
          </button>
        </div>

        <template v-else-if="loaded">
          <p
            v-if="refreshing"
            class="event-types-page__status"
            role="status"
          >
            Обновление списка…
          </p>

          <div
            v-if="hasError"
            class="event-types-page__error-banner"
            role="alert"
          >
            <p>Не удалось обновить Типы событий. Попробуйте ещё раз.</p>
            <button
              type="button"
              class="event-types-page__button event-types-page__button--secondary"
              :disabled="refreshing"
              @click="refresh"
            >
              Повторить
            </button>
          </div>

          <div
            v-if="eventTypes.length === 0"
            class="event-types-page__state"
          >
            <p>Типы событий ещё не созданы</p>
          </div>

          <ul
            v-else
            class="event-types-list"
            aria-label="Список Типов событий"
          >
            <li
              v-for="eventType in eventTypes"
              :key="eventType.id"
              class="event-type-card"
            >
              <div class="event-type-card__heading">
                <h2>{{ eventType.name }}</h2>
                <span class="event-type-card__duration">
                  {{ formatDuration(eventType.durationMinutes) }}
                </span>
              </div>
              <p class="event-type-card__id">
                {{ eventType.id }}
              </p>
              <p
                v-if="eventType.description !== null && eventType.description !== ''"
                class="event-type-card__description"
              >
                {{ eventType.description }}
              </p>
            </li>
          </ul>
        </template>
      </div>
    </div>
  </section>
</template>

<style scoped>
.event-types-page {
  width: 100%;
  max-width: var(--content-width);
  margin: 0 auto;
  padding: 3rem 1.5rem;
}

.event-types-page__header {
  display: flex;
  gap: 1.5rem;
  align-items: flex-start;
  justify-content: space-between;
  margin-bottom: 2rem;
}

.event-types-page__header h1 {
  margin: 0;
  font-size: 2.5rem;
  line-height: 1.15;
  letter-spacing: -0.025em;
}

.event-types-page__description {
  max-width: 42rem;
  margin: 0.75rem 0 0;
  color: var(--color-muted);
  font-size: 1.0625rem;
  line-height: 1.6;
}

.event-types-page__layout {
  display: grid;
  grid-template-columns: minmax(0, 24rem) minmax(0, 1fr);
  gap: 2rem;
  align-items: start;
}

.create-card {
  padding: 1.5rem;
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.875rem;
  box-shadow: 0 1px 2px rgb(15 23 42 / 5%);
}

.create-card h2 {
  margin: 0 0 1.25rem;
  font-size: 1.25rem;
  line-height: 1.3;
}

.create-form {
  display: grid;
  gap: 1.125rem;
}

.form-field {
  display: grid;
  gap: 0.375rem;
}

.form-field__label {
  font-size: 0.9375rem;
  font-weight: 650;
}

.form-field__input {
  width: 100%;
  min-height: 2.75rem;
  padding: 0.625rem 0.75rem;
  font: inherit;
  font-size: 0.9375rem;
  color: var(--color-text);
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.625rem;
}

.form-field__input:disabled {
  cursor: not-allowed;
  opacity: 0.65;
}

.form-field__input[aria-invalid='true'] {
  border-color: #d9534f;
}

.form-field__input--textarea {
  min-height: 6.5rem;
  resize: vertical;
}

.form-field__hint {
  margin: 0;
  color: var(--color-muted);
  font-size: 0.8125rem;
  line-height: 1.45;
}

.form-field__error {
  margin: 0;
  color: #b42318;
  font-size: 0.8125rem;
  line-height: 1.45;
}

.create-form__error {
  padding: 0.75rem 1rem;
  margin: 0;
  color: var(--color-text);
  font-size: 0.875rem;
  line-height: 1.5;
  background: #fff7f4;
  border: 1px solid #f3b7a4;
  border-radius: 0.625rem;
}

.create-form__submit {
  width: 100%;
}

.create-card__success {
  padding: 0.75rem 1rem;
  margin: 1rem 0 0;
  color: var(--color-text);
  font-size: 0.9375rem;
  line-height: 1.5;
  background: #f0faf3;
  border: 1px solid #b7e2c4;
  border-radius: 0.625rem;
}

.event-types-page__list {
  min-width: 0;
}

.event-types-page__button {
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

.event-types-page__button:disabled {
  cursor: not-allowed;
  opacity: 0.65;
}

.event-types-page__button--primary {
  color: #fff;
  background: var(--color-accent);
}

.event-types-page__button--primary:hover:not(:disabled) {
  background: var(--color-accent-hover);
}

.event-types-page__button--secondary {
  color: var(--color-text);
  background: #fff;
  border-color: var(--color-border);
}

.event-types-page__button--secondary:hover:not(:disabled) {
  background: var(--color-subtle);
}

.event-types-page__status {
  margin: 0 0 1rem;
  color: var(--color-muted);
  font-size: 0.9375rem;
}

.event-types-page__skeleton {
  display: grid;
  gap: 1rem;
}

.event-types-list {
  display: grid;
  gap: 1rem;
  padding: 0;
  margin: 0;
  list-style: none;
}

.event-type-card {
  padding: 1.25rem 1.5rem;
  background: #fff;
  border: 1px solid var(--color-border);
  border-radius: 0.875rem;
  box-shadow: 0 1px 2px rgb(15 23 42 / 5%);
}

.event-type-card__heading {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem 1rem;
  align-items: baseline;
  justify-content: space-between;
}

.event-type-card__heading h2 {
  margin: 0;
  font-size: 1.125rem;
  line-height: 1.4;
}

.event-type-card__duration {
  flex-shrink: 0;
  color: var(--color-muted);
  font-size: 0.875rem;
  font-weight: 600;
}

.event-type-card__id {
  margin: 0.375rem 0 0;
  color: var(--color-muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.875rem;
  overflow-wrap: anywhere;
}

.event-type-card__description {
  margin: 0.875rem 0 0;
  color: var(--color-muted);
  font-size: 0.9375rem;
  line-height: 1.6;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.event-type-card--skeleton {
  display: grid;
  gap: 0.75rem;
  min-height: 8.5rem;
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
  animation: event-types-shimmer 1.4s linear infinite;
}

.skeleton-line--title {
  width: 55%;
  height: 1.125rem;
}

.skeleton-line--short {
  width: 32%;
}

.event-types-page__state {
  padding: 1.5rem;
  color: var(--color-muted);
  background: rgb(255 255 255 / 75%);
  border: 1px solid var(--color-border);
  border-radius: 0.875rem;
}

.event-types-page__state p {
  margin: 0;
  font-size: 1rem;
  line-height: 1.6;
}

.event-types-page__state--error {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  align-items: center;
  justify-content: space-between;
  color: var(--color-text);
  border-color: #f3b7a4;
  background: #fff7f4;
}

.event-types-page__error-banner {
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

.event-types-page__error-banner p {
  margin: 0;
  font-size: 0.9375rem;
  line-height: 1.5;
}

@keyframes event-types-shimmer {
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
  .event-types-page {
    padding: 2rem 1rem;
  }

  .event-types-page__header {
    flex-direction: column;
    gap: 1rem;
    margin-bottom: 1.5rem;
  }

  .event-types-page__header h1 {
    font-size: 2rem;
  }

  .event-types-page__layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 1.5rem;
  }

  .event-type-card {
    padding: 1.125rem 1.25rem;
  }
}
</style>
