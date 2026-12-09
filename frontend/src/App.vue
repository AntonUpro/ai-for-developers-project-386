<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { health } from './api'

const status = ref<'loading' | 'ok' | 'error'>('loading')

onMounted(async () => {
  try {
    const { data, error } = await health()
    status.value = !error && data?.status === 'ok' ? 'ok' : 'error'
  } catch {
    status.value = 'error'
  }
})
</script>

<template>
  <main class="app">
    <h1>Calendar</h1>
    <p>Сервис бронирования звонков. Каркас проекта: фронтенд уже ходит в API по сгенерированному SDK.</p>
    <p data-testid="api-status">
      API: {{ status }}
    </p>
  </main>
</template>
