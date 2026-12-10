# Исследование: конкурентная защита от пересекающихся Бронирований

Дата: 2026-12-10. Тикет: [06-booking-concurrency-research](../issues/06-booking-concurrency-research.md).
Стек зафиксирован: Go + chi + PostgreSQL 18 + pgx + sqlc. Это исследование, код приложения не реализуется.

Вопрос: какой механизм PostgreSQL доказуемо не позволяет двум одновременным транзакциям сохранить пересекающиеся **Бронирования**, включая разные **Типы событий**, при допустимом примыкании интервалов (10:00–11:00 и 11:00–12:00)?

Ниже разделы «Документированные факты» опираются только на первичные источники (официальная документация PostgreSQL 18, исходный код PostgreSQL, pgx, sqlc). Раздел «Эмпирическая проверка» описывает эксперимент на живом PostgreSQL 18.7. Раздел «Рекомендации» — проектные выводы, а не цитаты из документации.

## Решение (кратко)

**Exclusion constraint `EXCLUDE USING gist (time_range WITH &&)` над `tstzrange` с границами `[)`** — штатный, документированный механизм именно для этой задачи. Проверка выполняется самой СУБД при вставке/обновлении с ожиданием незавершённых конкурирующих транзакций, поэтому два одновременных запроса не могут сохранить пересекающиеся Бронирования независимо от Типа события; примыкание разрешено, потому что оператор `&&` требует общих элементов. Дополнительно нужен `CHECK (start_at < end_at)`: пустой диапазон ни с чем не пересекается и без CHECK обошёл бы ограничение. Нарушение приходит в Go как `*pgconn.PgError` с кодом `23P01` (`exclusion_violation`) и именем ограничения — его и отображаем в `409 Conflict`. `btree_gist` для одного диапазонного столбца не требуется.

## Документированные факты

### 1. Exclusion constraints — назначение и семантика

- Exclusion constraint гарантирует, что при сравнении любых двух строк по указанным столбцам/выражениям указанными операторами хотя бы одно сравнение вернёт false или null. При добавлении ограничения автоматически создаётся индекс указанного типа. Источник: [PostgreSQL 18, §5.5.6 Exclusion Constraints](https://www.postgresql.org/docs/18/ddl-constraints.html#DDL-CONSTRAINTS-EXCLUSION).
- Грамматика: `EXCLUDE [ USING index_method ] ( exclude_element WITH operator [, ... ] ) index_parameters [ WHERE ( predicate ) ]`; `exclude_element` — столбец или выражение в скобках. Операторы должны быть коммутативными; метод доступа должен поддерживать `amgettuple`, на практике это GiST или SP-GiST. `WHERE` делает ограничение частичным. Источник: [CREATE TABLE, секция EXCLUDE](https://www.postgresql.org/docs/18/sql-createtable.html#SQL-CREATETABLE-EXCLUDE).
- Документация прямо приводит пример «non-overlapping» для диапазонного типа: `CREATE TABLE reservation (during tsrange, EXCLUDE USING GIST (during WITH &&));` — «That constraint will prevent any overlapping values from existing in the table at the same time». Ошибка при этом: `conflicting key value violates exclusion constraint ...`. Источник: [PostgreSQL 18, §8.17.10 Constraints on Ranges](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-CONSTRAINT).
- Ограничение не привязано к какому-либо другому столбцу: сравниваются **любые две строки таблицы**. Значит, пересечения запрещены глобально по таблице `bookings`, включая разные `event_type_id`, — без дополнительных условий (вывод из определения выше, подтверждён экспериментом ниже).

### 2. Диапазоны `tstzrange`, границы `[)` и примыкание

- `tstzrange` — встроенный диапазонный тип над `timestamp with time zone`. Источник: [§8.17.1 Built-in Range and Multirange Types](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-BUILTIN).
- Текстовая форма: `[` — включающая нижняя граница, `)` — исключающая верхняя; конструктор `tstzrange(lower, upper)` по умолчанию строит форму `[)`; трёхаргументная форма принимает `'()'`, `'(]'`, `'[)'`, `'[]'`. Источники: [§8.17.3 Inclusive and Exclusive Bounds](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-INCLUSIVITY), [§8.17.6 Constructing Ranges and Multiranges](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-CONSTRUCT).
- Оператор `&&` — «Do the ranges overlap, that is, **have any elements in common?**». У полуоткрытых диапазонов `[10:00,11:00)` и `[11:00,12:00)` общих элементов нет, поэтому `&&` возвращает false и примыкание не нарушает ограничение. Отдельный оператор `-|-` проверяет именно примыкание. Источник: [§9.20, таблица Range Operators](https://www.postgresql.org/docs/18/functions-range.html#RANGE-OPERATORS-TABLE).
- `timestamp`/`timestamptz` — непрерывный подтип (без канонизации шага, в отличие от `int4range`/`daterange`), поэтому форма `[)` не приводится к другой и семантика границ сохраняется как задано. Источник: [§8.17.7 Discrete Range Types](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-DISCRETE).
- GiST-индексы по диапазонам ускоряют `&&` и другие диапазонные операторы; ограничение использует тот же индекс. Источник: [§8.17.9 Indexing](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-INDEXING).

### 3. Пустые диапазоны — почему нужен отдельный CHECK

- Специальное значение `empty` — диапазон, не содержащий точек. Пример документации: `'[4,4)'::int4range` «includes no points (and will be normalized to 'empty')». Источник: [§8.17.5 Range Input/Output](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-IO).
- Поскольку `&&` определён через наличие общих элементов, пустой диапазон не пересекается ни с одним диапазоном и **не вызывает нарушения exclusion constraint**. Прямое следствие определения оператора ([§9.20](https://www.postgresql.org/docs/18/functions-range.html#RANGE-OPERATORS-TABLE)); экспериментально подтверждено ниже для `tstzrange`.
- Косвенное подтверждение в документации: для нового в PostgreSQL 18 механизма `UNIQUE (... WITHOUT OVERLAPS)` (реализованного через `EXCLUDE ... WITH &&`) отдельно оговорено «Empty ranges/multiranges are not permitted», а в исходном коде эта проверка реализована специальной ошибкой `check_violation`. Источники: [CREATE TABLE, секция UNIQUE](https://www.postgresql.org/docs/18/sql-createtable.html#SQL-CREATETABLE-PARMS-UNIQUE), [execIndexing.c, `ExecWithoutOverlapsNotEmpty`](https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/executor/execIndexing.c). Для «голого» `EXCLUDE` такой встроенной проверки нет.
- Конструктор диапазона с нижней границей больше верхней выбрасывает ошибку (эксперимент: SQLSTATE `22000`, «range lower bound must be less than or equal to range upper bound»), а равные границы при `[)` дают `empty`. Поэтому единственный «опасный» случай для нашего правила — `start_at = end_at`, закрываемый `CHECK (start_at < end_at)`.

### 4. Конкурентные вставки и транзакционное поведение

Первичный источник — комментарии и код исполнителя PostgreSQL: [src/backend/executor/execIndexing.c (REL_18_STABLE)](https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/executor/execIndexing.c).

- Заголовок файла, раздел «Exclusion Constraints»: после вставки кортежа в индекс выполняется отдельное сканирование индекса на предмет конфликтующих кортежей; при конфликте выбрасывается ошибка и транзакция прерывается. **«If the conflicting tuple's inserter or deleter is in-progress, we wait for it to finish first»** — при конфликте со строкой незавершённой транзакции вставляющая транзакция ждёт её завершения.
- Механика в `check_exclusion_or_unique_constraint`: поиск конфликтов идёт по специальному `DirtySnapshot`, который видит в том числе ещё не зафиксированные («not visible yet») кортежи; при обнаружении конфликта с in-progress транзакцией выполняется `XactLockTableWait(...)` с причиной `XLTW_RecheckExclusionConstr`, затем сканирование повторяется (`goto retry`). После COMMIT конкурента повторная проверка находит конфликт → ошибка `ERRCODE_EXCLUSION_VIOLATION`; после ROLLBACK конкурента конфликт исчезает → вставка успешна.
- Проверка выполняется исполнителем на уровне вставки индексных кортежей и не зависит от MVCC-снимка запроса, поэтому специального уровня изоляции не требуется; достаточно одиночного `INSERT` (подтверждено экспериментом на уровне изоляции по умолчанию READ COMMITTED).
- Возможна **взаимоблокировка**: если два бэкенда одновременно вставили конфликтующие кортежи и начали ждать друг друга, deadlock detector прерывает одну из транзакций. Цитата: «The deadlock detector will detect that, and abort one of the transactions. That's fairly harmless, as one of them was bound to abort with a "duplicate key error" anyway, although you get a different error message». То есть проигравший обычно получает `23P01`, но в отдельных гонках возможен и `40P01` (`deadlock_detected`, код — [Appendix A](https://www.postgresql.org/docs/18/errcodes-appendix.html)).
- Отложенность: `NOT DEFERRABLE` — по умолчанию, проверка сразу после каждой команды; `DEFERRABLE`/`INITIALLY DEFERRED` переносит проверку на конец транзакции. Отложенные ограничения не могут быть арбитрами `ON CONFLICT`. Источник: [CREATE TABLE, DEFERRABLE / INITIALLY](https://www.postgresql.org/docs/18/sql-createtable.html#SQL-CREATETABLE-PARMS-DEFERRABLE). В execIndexing.c уточняется, что даже для deferred-ограничения первичное сканирование всё равно выполняется сразу, а на конец транзакции выносится перепроверка.
- Ограничение для секционированных таблиц: exclusion constraint в иерархии секций обязан включать все столбцы ключа секционирования со сравнением на равенство — глобальное непересечение «через всю секционированную таблицу» по одному диапазону невозможно. Для одиночной несекционированной `bookings` это несущественно. Источник: [CREATE TABLE, секция EXCLUDE](https://www.postgresql.org/docs/18/sql-createtable.html#SQL-CREATETABLE-EXCLUDE).

### 5. btree_gist — когда нужен и когда нет

- `btree_gist` предоставляет GiST-оперклассы с B-tree-семантикой для скалярных типов (int, text, uuid, timestamptz и др.), позволяя сочетать в одном exclusion constraint равенство по скаляру с `&&` по диапазону. Пример документации: `EXCLUDE USING GIST (room WITH =, during WITH &&)` — непересечение только в пределах одинакового `room`. Модуль «trusted», ставится не-суперпользователем с правом CREATE. Источники: [F.8 btree_gist](https://www.postgresql.org/docs/18/btree-gist.html), [§8.17.10](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-CONSTRAINT).
- Для одного диапазонного столбца `EXCLUDE USING gist (time_range WITH &&)` расширение **не требуется**: диапазонные типы имеют встроенную GiST-поддержку ([§8.17.9](https://www.postgresql.org/docs/18/rangetypes.html#RANGETYPES-INDEXING); пример §8.17.10 не устанавливает btree_gist). В нашей предметной области Владелец один и правило глобально, поэтому скалярной равенствующей части нет.

### 6. Коды ошибок и поля для отображения в 409

- SQLSTATE `23P01` = `exclusion_violation`; `23514` = `check_violation`; `40P01` = `deadlock_detected`. Источник: [PostgreSQL 18, Appendix A. PostgreSQL Error Codes](https://www.postgresql.org/docs/18/errcodes-appendix.html).
- Документация рекомендует проверять именно код ошибки, а не текст; имя ограничения, таблицы и т.п. передаётся отдельными полями ошибки, причём полное покрытие этих полей гарантировано для класса 23 (integrity constraint violation). Источник: там же, вводная часть Appendix A.
- В исходнике ошибка формируется как `errcode(ERRCODE_EXCLUSION_VIOLATION)` + `errtableconstraint(...)` — то есть имя ограничения присутствует в структурированном поле. Источник: [execIndexing.c](https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/executor/execIndexing.c).
- pgx представляет ошибку сервера типом `*pgconn.PgError` с полями `Code`, `Message`, `Detail`, `ConstraintName`, `TableName` и др. и методом `SQLState()`. Источник: [pgconn/errors.go](https://github.com/jackc/pgx/blob/master/pgconn/errors.go), [pkg.go.dev/pgconn.PgError](https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#PgError).

### 7. pgx: представление `tstzrange`

- Обобщённый тип `pgtype.Range[T any]` с полями `Lower T`, `Upper T`, `LowerType BoundType`, `UpperType BoundType`, `Valid bool`. Константы `BoundType`: `Inclusive`, `Exclusive`, `Unbounded`, `Empty`. `Range` реализует `IsNull`, `BoundTypes`, `Bounds`, `ScanNull`, `ScanBounds`, `SetBoundTypes`. Источник: [pgtype/range.go](https://github.com/jackc/pgx/blob/master/pgtype/range.go), [pkg.go.dev/pgtype.Range](https://pkg.go.dev/github.com/jackc/pgx/v5/pgtype#Range).
- Кодирование/декодирование любых диапазонов (text и binary форматы) выполняет `RangeCodec` через интерфейсы `RangeValuer`/`RangeScanner`; OID `tstzrange` зарегистрирован (`TstzrangeOID = 3910`). Источники: [pgtype/range_codec.go](https://github.com/jackc/pgx/blob/master/pgtype/range_codec.go), [pgtype/pgtype.go](https://github.com/jackc/pgx/blob/master/pgtype/pgtype.go).
- Для `tstzrange` используется `pgtype.Range[pgtype.Timestamptz]` (см. следующий пункт по sqlc). Конструирование значения в Go: `Lower`/`Upper` — `pgtype.Timestamptz{Time: t, Valid: true}`, `LowerType: pgtype.Inclusive`, `UpperType: pgtype.Exclusive`, `Valid: true` (следует из определения структуры; при рекомендуемой схеме с генерируемым столбцом конструировать диапазон в Go вообще не нужно).

### 8. sqlc: отображение типов PostgreSQL в Go

- В генераторе sqlc для драйвера `pgx/v5`: `tstzrange` → `pgtype.Range[pgtype.Timestamptz]`, `timestamptz` → `pgtype.Timestamptz` (вне зависимости от NOT NULL), `timestamp` → `pgtype.Timestamp`. Для pgx/v4 `tstzrange` → `pgtype.Tstzrange`. Источник: [sqlc, internal/codegen/golang/postgresql_type.go](https://github.com/sqlc-dev/sqlc/blob/main/internal/codegen/golang/postgresql_type.go).
- Следствие для схемы: если `time_range tstzrange` — столбец таблицы, sqlc сгенерирует его в модели как `pgtype.Range[pgtype.Timestamptz]`, а `start_at`/`end_at` — как `pgtype.Timestamptz`. Запись в генерируемый столбец запрещена СУБД (см. ниже), поэтому `INSERT` должен перечислять только обычные столбцы; чтение `time_range` (например, через `RETURNING *`) поддержано кодеком pgx.

### 9. Генерируемые столбцы для диапазона

- `GENERATED ALWAYS AS (expr) STORED` вычисляется при записи и хранится как обычный столбец; выражение может использовать только immutable-функции и столбцы текущей строки; прямая запись в генерируемый столбец запрещена (в `INSERT`/`UPDATE` можно указать только `DEFAULT`). Источник: [PostgreSQL 18, §5.4 Generated Columns](https://www.postgresql.org/docs/18/ddl-generated-columns.html).
- `tstzrange(start_at, end_at, '[)')` — встроенный конструктор, удовлетворяющий этим ограничениям; работоспособность связки «генерируемый stored-столбец + exclusion constraint по нему» подтверждена экспериментом ниже (ограничение создаёт GiST-индекс по этому столбцу).

## Эмпирическая проверка (PostgreSQL 18.7)

Временный контейнер `postgres:18-alpine` (PostgreSQL 18.7), отдельная одноразовая БД; после проверок контейнер удалён. Уровень изоляции — READ COMMITTED по умолчанию. Схема-кандидат:

```sql
CREATE TABLE bookings (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  event_type_id bigint NOT NULL,
  guest_name    text   NOT NULL,
  guest_email   text   NOT NULL,
  start_at      timestamptz NOT NULL,
  end_at        timestamptz NOT NULL,
  time_range    tstzrange GENERATED ALWAYS AS (tstzrange(start_at, end_at, '[)')) STORED,
  CONSTRAINT bookings_time_valid CHECK (start_at < end_at),
  CONSTRAINT bookings_no_overlap EXCLUDE USING gist (time_range WITH &&)
);
```

Результаты (psql, SQLSTATE из переменной psql `:SQLSTATE`):

| Проверка | Результат |
| --- | --- |
| Вставка 10:00–11:00 (тип 1) | успех, `time_range` хранится как `["2027-01-10 10:00:00+00","2027-01-10 11:00:00+00")` |
| Пересечение 10:30–11:00 (тип 2) | `23P01`, `conflicting key value violates exclusion constraint "bookings_no_overlap"` |
| Примыкание справа 11:00–12:00 (тип 2) | успех (`00000`) |
| Примыкание слева 09:00–10:00 | успех |
| Точный дубликат 10:00–11:00 другого типа | `23P01` |
| Охватывающий диапазон 09:30–11:30 | `23P01` |
| `tstzrange(t, t, '[)')` | нормализуется в `empty`; `tstzrange(...) && 'empty'` → `f` |
| `start_at = end_at` (нулевая длительность) | `23514`, нарушение `bookings_time_valid` (в DETAIL видно `time_range = empty`) |
| `start_at > end_at` | `22000`, ошибка конструктора диапазона |
| Verbose-вывод ошибки | поля `CONSTRAINT NAME: bookings_no_overlap`, `TABLE NAME: bookings`, `LOCATION: check_exclusion_or_unique_constraint, execIndexing.c:954` |

Конкурентные сценарии (два независимых сеанса psql):

- **A. Ожидание и отказ после COMMIT конкурента.** Транзакция 1: `BEGIN; INSERT 13:00–14:00; pg_sleep(4); COMMIT`. Транзакция 2 (через 1 с после старта первой): `INSERT 13:30–14:30` — завершилась через ~3 с (т.е. ждала транзакцию 1) и получила `23P01` после её COMMIT.
- **B. Ожидание и успех после ROLLBACK конкурента.** Аналогично, но транзакция 1 делает `ROLLBACK`: вставка 15:30–16:30 ждала ~3 с и успешно зафиксировалась; строки транзакции 1 в таблице нет.
- **C. Гонка одновременных вставок.** 10 раундов по два одновременных (фоновых) `INSERT` одного и того же диапазона с разными `event_type_id`, каждый в автокоммите: в каждом раунде ровно одна вставка успешна, вторая получила `23P01`; в БД ровно по одной строке на день раунда. Ошибок `40P01` в этих раундах не наблюдалось (но она документированно возможна, см. §4).
- **D. Одновременные примыкающие вставки** 11:00–12:00 и 12:00–13:00: обе успешны.

Вывод: эксперимент полностью согласуется с документацией и исходным кодом, включая блокирующее ожидание незавершённой транзакции.

## Рекомендации

Это проектные решения по результатам исследования, а не цитаты документации.

### Схема БД

1. Хранить в `bookings` обычные столбцы `start_at`/`end_at timestamptz NOT NULL` (их удобно отдавать в API и использовать в sqlc-запросах) и **генерируемый** столбец `time_range tstzrange GENERATED ALWAYS AS (tstzrange(start_at, end_at, '[)')) STORED`. Так форма `[)` зафиксирована в одном месте — в DDL, а Go-коду не нужно конструировать диапазоны вообще.
2. `CONSTRAINT bookings_no_overlap EXCLUDE USING gist (time_range WITH &&)` — без скалярных частей: правило глобально для всех Типов событий, Владелец один. Ограничение **не** объявлять `DEFERRABLE` — проверка по умолчанию немедленная, ошибка приходит на сам `INSERT`.
3. `CONSTRAINT bookings_time_valid CHECK (start_at < end_at)` — обязательная защита от пустых диапазонов (`empty` не пересекается ни с чем и обошёл бы EXCLUDE) и от «перевёрнутых» интервалов. Это же ограничение страхует доменное правило ненулевой длительности.
4. `btree_gist` не подключать, пока не появится скалярная равенствующая часть (например, несколько Владельцев с `owner_id WITH =` — тогда расширение понадобится).
5. Альтернатива «один диапазонный столбец вместо start/end» возможна (sqlc отобразит его в `pgtype.Range[pgtype.Timestamptz]`), но рекомендуемый вариант с двумя timestamptz + генерируемым диапазоном проще для API и запросов свободных Слотов.
6. Секционировать `bookings` не планировать: глобальное exclusion-ограничение по диапазону через всю секционированную таблицу невозможно (см. §4).

### Транзакционные границы

1. Создание Бронирования — **одиночный `INSERT`** (с `RETURNING`), без предварительного `SELECT` на занятость: такой SELECT не нужен и был бы гонкой, а ограничение проверяется на вставке с ожиданием конкурентов. Специальных уровней изоляции и явного `BEGIN` для одиночной вставки не требуется.
2. Если создание Бронирования когда-либо будет включать несколько записей в одной транзакции, конфликт проявится на `INSERT` (немедленное ограничение) либо при ожидании конкурента — обрабатывать его нужно на уровне всей транзакции (после ошибки транзакция прервана).
3. Ожидание конкурирующей транзакции означает, что `INSERT` может занять заметное время, если конкурент держит транзакцию открытой; в нашем сценарии (короткие автокоммит-вставки) это не проблема, но разумный `statement_timeout`/таймаут контекста запроса стоит предусмотреть эксплуатационно.

### Отображение ошибок в HTTP

1. В слое доступа к данным/сервисе: `errors.As(err, &pgErr)` для `*pgconn.PgError`; если `pgErr.Code == "23P01"` **и** `pgErr.ConstraintName == "bookings_no_overlap"` → доменная ошибка «Слот занят» → `409 Conflict`. Проверка имени ограничения отделяет наш конфликт от других возможных exclusion-ограничений.
2. `23514` от `bookings_time_valid` → ошибка валидации входа (`400`), не `409`.
3. Редкий `40P01` при одновременных вставках (документированная замена `23P01` в deadlock-гонке) обрабатывать как конфликт занятого времени (`409`) либо повторить запрос один раз; не считать его «неизвестной» ошибкой. Это рекомендация на основании §4, а не гарантия документации.
4. `INSERT ... ON CONFLICT` для упрощения обработки не требуется; если когда-либо понадобится — помнить, что deferrable-ограничения не могут быть его арбитрами.

### Интеграционный тест гонки (Go, реальный PostgreSQL)

Тесты только против настоящей БД (docker compose / testcontainers), не против моков; каждая горутина использует своё соединение из `pgxpool`.

1. **Последовательная матрица** (как в эксперименте): базовая бронь 10:00–11:00; пересечения (частичное, точный дубликат, охватывающее, вложенное) и тот же диапазон с **другим** `event_type_id` → `*pgconn.PgError` с `Code == "23P01"`, `ConstraintName == "bookings_no_overlap"`; примыкания 09:00–10:00 и 11:00–12:00 → успех; `start_at = end_at` → `23514`.
2. **Детерминированная гонка с ожиданием**: T1 `BEGIN; INSERT`; T2 в горутине `INSERT` пересекающегося диапазона; проверить, что T2 не завершилась за короткий таймаут (заблокирована); `COMMIT` T1 → T2 возвращает `23P01`. Симметричный вариант: `ROLLBACK` T1 → T2 успешна. Этот тест проверяет именно механизм ожидания, а не только финальное состояние.
3. **Стресс-гонка**: N ≥ 2 горутин одновременно (барьер через канал/`sync.WaitGroup`) вставляют одинаковый/пересекающийся диапазон в автокоммите; утверждения: ровно один успех, у остальных `23P01` (допустить `40P01`, см. §4), в БД ровно одна строка; повторить несколько раундов.
4. **Примыкание под конкуренцией**: одновременные 10:00–11:00 и 11:00–12:00 — обе успешны.
5. **HTTP-уровень**: на тестовом сервере с реальной БД два одновременных `POST` на один Слот → ровно один `201` и один `409`; отдельно проверить, что `409` возвращается и для разных Типов событий на пересекающееся время.

## Ограничения и оговорки

- Exclusion constraint защищает целостность на уровне строк одной таблицы (или одной секции); он не проверяет принадлежность Слоту Окну записи, рабочим часам и длительности Типа события — это отдельные правила (валидация/триггеры/запросы), здесь не рассматриваются.
- Механизм не отменяет чтение занятых интервалов для построения календаря: для отображения Слотов по-прежнему нужны запросы по `time_range` (тот же GiST-индекс ускоряет `&&`).
- Ошибка `23P01` гарантированно приходит проигравшей транзакции; в редкой deadlock-гонке вместо неё возможен `40P01` — обработчик должен покрывать оба случая (см. рекомендации).
- Все утверждения о поведении проверены на PostgreSQL 18.7; используемые механизмы (EXCLUDE, GiST по диапазонам, tstzrange) стабильны и задокументированы в ветке 18.

## Источники

Документация PostgreSQL 18:

- §5.5.6 Exclusion Constraints — https://www.postgresql.org/docs/18/ddl-constraints.html#DDL-CONSTRAINTS-EXCLUSION
- CREATE TABLE (EXCLUDE, DEFERRABLE, UNIQUE/WITHOUT OVERLAPS) — https://www.postgresql.org/docs/18/sql-createtable.html
- §8.17 Range Types (в т.ч. §8.17.9 Indexing, §8.17.10 Constraints on Ranges) — https://www.postgresql.org/docs/18/rangetypes.html
- §9.20 Range/Multirange Functions and Operators — https://www.postgresql.org/docs/18/functions-range.html
- §5.4 Generated Columns — https://www.postgresql.org/docs/18/ddl-generated-columns.html
- F.8 btree_gist — https://www.postgresql.org/docs/18/btree-gist.html
- Appendix A. PostgreSQL Error Codes — https://www.postgresql.org/docs/18/errcodes-appendix.html

Исходный код PostgreSQL (ветка REL_18_STABLE):

- src/backend/executor/execIndexing.c — конкурентная проверка exclusion constraints, ожидание in-progress транзакций, deadlock, формирование ошибки — https://github.com/postgres/postgres/blob/REL_18_STABLE/src/backend/executor/execIndexing.c

pgx:

- pgtype/range.go (`Range[T]`, `BoundType`) — https://github.com/jackc/pgx/blob/master/pgtype/range.go
- pgtype/range_codec.go (RangeCodec, RangeValuer/RangeScanner) — https://github.com/jackc/pgx/blob/master/pgtype/range_codec.go
- pgtype/pgtype.go (OID типов, включая TstzrangeOID) — https://github.com/jackc/pgx/blob/master/pgtype/pgtype.go
- pgconn/errors.go (`PgError`, `ConstraintName`, `SQLState()`) — https://github.com/jackc/pgx/blob/master/pgconn/errors.go
- Документация пакетов — https://pkg.go.dev/github.com/jackc/pgx/v5/pgtype#Range и https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#PgError

sqlc:

- internal/codegen/golang/postgresql_type.go (отображение `tstzrange` → `pgtype.Range[pgtype.Timestamptz]` для pgx/v5) — https://github.com/sqlc-dev/sqlc/blob/main/internal/codegen/golang/postgresql_type.go

Эмпирическая проверка: одноразовый контейнер `postgres:18-alpine` (PostgreSQL 18.7), сценарии psql из раздела «Эмпирическая проверка»; контейнер после проверок удалён.
