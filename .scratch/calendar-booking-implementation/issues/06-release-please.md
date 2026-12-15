# 06: Автоматизация релизов

**Specification:** [Спецификация: Календарь звонков](../../calendar-booking-spec/spec.md)

**What to build:** После появления первой продуктовой функции изменения Conventional Commits автоматически собираются в release PR с версией и журналом изменений. После ручного слияния release PR публикуются версионный тег и GitHub Release.

**Blocked by:** 01 — «Просмотр Типов событий и контрактная цепочка»

**Status:** done

- [x] GitHub Actions запускает release-please на push в `main` и имеет только необходимые разрешения для изменения репозитория и release PR.
- [x] Конфигурация использует `release-type: simple`; manifest фиксирует начальную версию `0.0.0`.
- [x] Conventional Commits являются источником выпускаемых изменений; существующие правила коммитов сохраняются.
- [x] После первой функции release-please предлагает версию `0.1.0`, release PR и журнал изменений.
- [x] Release PR не сливается автоматически. После его ручного слияния создаются тег вида `vX.Y.Z` и GitHub Release.
- [x] Последующие Conventional Commits корректно обновляют release PR и версию до момента его слияния.
- [x] Публикация npm-пакета и Docker-образа и автоматический деплой этим тикетом не добавляются.
- [x] Настройка не изменяет существующий обязательный CI и не блокирует разработку тикетов 02–05.
- [x] Выполнение workflow и создание release PR проверены на реальном репозитории после слияния первой функции; результат и ссылка на release PR записаны в результате тикета.
- [x] Полный `mise run check` проходит после добавления release-конфигурации.

## Результат

- Добавлен workflow `.github/workflows/release-please.yml`: запуск только на push в `main`, разрешения `contents: write` и `pull-requests: write`, `concurrency`, чтобы запуски не накладывались. Никакие другие разрешения не выдаются.
- Добавлены `release-please-config.json` (`release-type: simple`, корневой пакет `.`, `initial-version: 0.1.0`) и `.release-please-manifest.json` с начальной версией `0.0.0`. Конфигурация проверена по официальной JSON-схеме release-please.
- Источник версий и журнала изменений — существующие Conventional Commits; правила коммитов (`hk`-хук `commit-msg`) не менялись. Автоматическое слияние release PR, публикация npm-пакета и Docker-образа, деплой не настраивались.
- В README добавлен раздел «Релизы» с описанием процесса.
- Попутно исправлен `docker-compose.yml`: в образе `postgres:18` PGDATA находится в `/var/lib/postgresql/18/docker`, поэтому том монтируется в `/var/lib/postgresql`. Со старым путём контейнер завершался с ошибкой, и обязательный CI падал на шаге «Start PostgreSQL» начиная с первого продуктового тикета; после исправления `ci` на `main` зелёный.

### Проверка на реальном репозитории

- Release PR: [#1 chore(main): release 0.1.0](https://github.com/AntonUpro/ai-for-developers-project-386/pull/1) — открыт, версия `0.1.0`, в PR добавлены `CHANGELOG.md` с разделом `## 0.1.0` и обновлённый `.release-please-manifest.json`.
- Первый запуск workflow на `main` упал с `GitHub Actions is not permitted to create or approve pull requests`: в репозитории была выключена настройка `Settings → Actions → General → Workflow permissions → Allow GitHub Actions to create and approve pull requests`. После её включения и повторного запуска workflow завершился успешно, PR создан.
- Проверено обновление открытого PR: повторный push в `main` изменил версию и журнал изменений в том же PR #1 (изначально release-please с настройками по умолчанию предлагал `1.0.0`, после `initial-version: 0.1.0` — `0.1.0`); ветка `release-please--branches--main` переписана, title и тело PR обновлены без создания нового PR.
- Release PR намеренно не слит: слияние и следующее за ним создание тега `v0.1.0` и GitHub Release остаются ручным действием Владельца. Автоматического слияния в конфигурации нет, `skip-github-release` не выставлен, поэтому тег и Release создаст тот же workflow после слияния PR.
- `hexlet-check` падает по причинам своей Docker-сборки; он не входит в `mise run check`, не изменялся и к release-конфигурации отношения не имеет.
- Полный `mise run check` (контракт, линтеры, типы, Go-, Vue- и Playwright-тесты) проходит после добавления конфигурации.
