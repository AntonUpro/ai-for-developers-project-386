<script setup lang="ts">
import { RouterLink } from 'vue-router'
</script>

<template>
  <section
    class="home-page"
    aria-labelledby="home-title"
  >
    <div class="home-page__inner">
      <div class="home-page__copy">
        <p class="home-page__eyebrow">
          Быстрая запись на звонок
        </p>
        <h1 id="home-title">
          Calendar
        </h1>
        <p class="home-page__description">
          Выберите свободный слот и создайте бронирование без лишних шагов.
        </p>
        <RouterLink
          class="home-page__cta"
          to="/book"
        >
          Записаться
          <svg
            viewBox="0 0 20 20"
            fill="none"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M4 10h12M11 5l5 5-5 5" />
          </svg>
        </RouterLink>
      </div>

      <aside
        class="home-page__card"
        aria-labelledby="how-it-works-title"
      >
        <h2 id="how-it-works-title">
          Как работает сервис
        </h2>
        <ul>
          <li>Выберите тип события</li>
          <li>Выберите день и свободный слот в окне записи на 14 дней</li>
          <li>Подтвердите бронирование, указав имя и email</li>
        </ul>
      </aside>
    </div>
  </section>
</template>

<style scoped>
.home-page {
  min-height: calc(100vh - var(--header-height));
  min-height: calc(100svh - var(--header-height));
  background:
    radial-gradient(circle at 8% 0%, rgb(191 219 254 / 75%), transparent 45%),
    radial-gradient(circle at 92% 0%, rgb(254 215 170 / 70%), transparent 43%),
    linear-gradient(180deg, #f8fbff 0%, var(--color-page) 100%);
}

.home-page__inner {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 3rem;
  align-items: start;
  width: 100%;
  max-width: var(--content-width);
  margin: 0 auto;
  padding: 3.5rem 1.5rem;
}

.home-page__eyebrow {
  display: inline-flex;
  margin: 0 0 1.25rem;
  padding: 0.375rem 0.75rem;
  color: #53677f;
  font-size: 0.75rem;
  font-weight: 650;
  letter-spacing: 0.02em;
  text-transform: uppercase;
  background: rgb(255 255 255 / 75%);
  border-radius: 9999px;
}

.home-page h1 {
  margin: 0;
  font-size: 3rem;
  line-height: 1.1;
  letter-spacing: -0.03em;
}

.home-page__description {
  max-width: 34rem;
  margin: 1.25rem 0 0;
  color: var(--color-muted);
  font-size: 1.125rem;
  line-height: 1.6;
}

.home-page__cta {
  display: inline-flex;
  gap: 0.625rem;
  align-items: center;
  justify-content: center;
  min-width: 10rem;
  min-height: 3rem;
  margin-top: 1.75rem;
  padding: 0.75rem 1.25rem;
  color: #fff;
  font-weight: 650;
  text-decoration: none;
  background: var(--color-accent);
  border-radius: 0.625rem;
  box-shadow: 0 1px 2px rgb(15 23 42 / 8%);
}

.home-page__cta:hover {
  background: var(--color-accent-hover);
}

.home-page__cta svg {
  width: 1.125rem;
  height: 1.125rem;
}

.home-page__card {
  padding: 1.5rem;
  background: rgb(255 255 255 / 82%);
  border: 1px solid var(--color-border);
  border-radius: 0.875rem;
  box-shadow: 0 1px 2px rgb(15 23 42 / 5%);
}

.home-page__card h2 {
  margin: 0 0 1rem;
  font-size: 1.125rem;
  line-height: 1.4;
}

.home-page__card ul {
  display: grid;
  gap: 0.75rem;
  margin: 0;
  padding: 0;
  list-style: none;
}

.home-page__card li {
  position: relative;
  padding-left: 1rem;
  color: var(--color-muted);
  font-size: 0.9375rem;
  line-height: 1.55;
}

.home-page__card li::before {
  position: absolute;
  top: 0.6em;
  left: 0;
  width: 0.25rem;
  height: 0.25rem;
  content: '';
  background: #7c93ad;
  border-radius: 50%;
}

@media (max-width: 48rem) {
  .home-page {
    min-height: auto;
  }

  .home-page__inner {
    grid-template-columns: 1fr;
    gap: 2rem;
    padding: 2.5rem 1rem 3rem;
  }
}

@media (max-width: 30rem) {
  .home-page h1 {
    font-size: 2.5rem;
  }

  .home-page__eyebrow {
    font-size: 0.6875rem;
  }

  .home-page__card {
    padding: 1.25rem;
  }
}
</style>
