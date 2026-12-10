# frontend

Vue 3 + Vite + TypeScript. Команды запускаются из корня репозитория через mise — см. корневые `README.md` и `AGENTS.md`.

- `src/api/` — сгенерированный SDK из `api/openapi/openapi.yaml`, не редактировать вручную (`mise run generate`).
- `src/App.vue` — общий каркас приложения с шапкой и `RouterView`.
- `src/components/` — общие компоненты интерфейса.
- `src/views/` — главная страница и страницы-заглушки записи и предстоящих бронирований.
- `src/router/` — маршруты `vue-router`.
- `src/App.spec.ts` — тесты главной страницы и маршрутизации (Vitest + @vue/test-utils).
