<script setup lang="ts">
import { RouterLink } from 'vue-router'
</script>

<template>
  <header class="app-header">
    <div class="app-header__inner">
      <RouterLink
        class="app-header__brand"
        to="/"
        aria-label="Calendar — на главную"
      >
        <svg
          class="app-header__brand-icon"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <rect
            x="3"
            y="5"
            width="18"
            height="16"
            rx="3"
          />
          <path d="M8 3v4M16 3v4M3 10h18" />
          <path d="m12 12 .8 1.6 1.7.2-1.2 1.2.3 1.7-1.6-.8-1.6.8.3-1.7-1.2-1.2 1.7-.2.8-1.6Z" />
        </svg>
        <span>Calendar</span>
      </RouterLink>

      <nav
        class="app-header__nav"
        aria-label="Основная навигация"
      >
        <RouterLink
          class="app-header__link"
          active-class="app-header__link--active"
          to="/book"
        >
          Записаться
        </RouterLink>
        <RouterLink
          class="app-header__link"
          active-class="app-header__link--active"
          to="/event-types"
        >
          Типы событий
        </RouterLink>
        <RouterLink
          class="app-header__link"
          active-class="app-header__link--active"
          to="/bookings"
        >
          Предстоящие бронирования
        </RouterLink>
      </nav>
    </div>
  </header>
</template>

<style scoped>
.app-header {
  position: relative;
  z-index: 1;
  height: var(--header-height);
  background: rgb(255 255 255 / 92%);
  border-bottom: 1px solid var(--color-border);
}

.app-header__inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  width: 100%;
  max-width: var(--content-width);
  height: 100%;
  margin: 0 auto;
  padding: 0 1.5rem;
}

.app-header__brand {
  display: inline-flex;
  flex-shrink: 0;
  gap: 0.5rem;
  align-items: center;
  color: var(--color-text);
  font-size: 1.125rem;
  font-weight: 700;
  text-decoration: none;
}

.app-header__brand-icon {
  width: 1.25rem;
  height: 1.25rem;
  color: var(--color-accent);
}

.app-header__nav {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem;
  align-items: center;
  justify-content: flex-end;
}

.app-header__link {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 2.75rem;
  padding: 0.5rem 0.75rem;
  color: var(--color-muted);
  font-size: 0.875rem;
  text-decoration: none;
  border-radius: 0.5rem;
}

.app-header__link:hover,
.app-header__link--active {
  color: var(--color-text);
  background: var(--color-subtle);
}

@media (max-width: 48rem) {
  .app-header {
    height: auto;
    min-height: var(--header-height);
  }

  .app-header__inner {
    flex-wrap: wrap;
    padding: 0.75rem 1rem;
  }
}

@media (max-width: 30rem) {
  .app-header__nav {
    width: 100%;
  }

  .app-header__link {
    flex: 1 1 auto;
    min-width: 0;
    padding: 0.5rem;
    line-height: 1.25;
    text-align: center;
    overflow-wrap: anywhere;
  }
}
</style>
