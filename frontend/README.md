# frontend

Vue 3 + Vite + TypeScript. Команды запускаются из корня репозитория через mise — см. корневые `README.md` и `AGENTS.md`.

- `src/api/` — сгенерированный SDK из `api/openapi/openapi.yaml`, не редактировать вручную (`mise run generate`).
- `src/App.vue` — страница каркаса, вызывает `GET /api/health` через SDK.
- `src/App.spec.ts` — дымовой тест (Vitest + @vue/test-utils).
