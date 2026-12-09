# AGENTS.md

## Проект

«Календарь звонков» (Хекслет): сервис бронирования по типу Calendly. Монорепозиторий:

- `api/` — TypeSpec (`main.tsp`) → `openapi/openapi.yaml`.
- `backend/` — Go + chi. Сгенерировано: `internal/api/api.gen.go`. Реализация: `internal/server/`, вход `cmd/server/main.go`.
- `frontend/` — Vue 3 + Vite + TS. Сгенерированный SDK: `src/api/`.

API смонтировано под `/api` (в спецификации пути без префикса, `StripPrefix` в `internal/server/server.go`). Остальные пути — SPA-статика из `STATIC_DIR` (по умолчанию `frontend/dist`).

## Команды

Версии инструментов — в `mise.toml`; нужны mise и Docker.

- `mise install && mise run install` — установка инструментов и зависимостей.
- `mise run check` — все проверки (линтеры, типы, тесты). Запускать перед коммитом; CI вызывает ту же команду.
- `mise run test` / `mise run lint` / `mise run build` — отдельные стадии.
- `mise run generate` — перегенерация после правки `api/main.tsp`.
- `mise run dev:backend` / `mise run dev:frontend` — локальный запуск; `mise daemons start|stop|logs` — фоном.
- `docker compose up -d postgres` — локальная PostgreSQL.

## Правила

- Коммиты строго **Conventional Commits** (`feat:`, `fix:`, `chore:`, `docs:`, …); проверяется hk-хуком `commit-msg`, проверки перед коммитом — хук `pre-commit`.
- Контракт меняется только в `api/main.tsp` с последующим `mise run generate`. Сгенерированные файлы (`api/openapi/`, `backend/internal/api/api.gen.go`, `frontend/src/api/`) вручную не редактировать.
- Термины — только из `GLOSSARY.md`; труднообратимые архитектурные решения фиксировать в `docs/adr/` (стек — ADR-0001).
