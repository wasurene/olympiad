# Матрица «требование — экран — проверка» (V2)

Обозначения проверок: **M** — модульные Go-тесты, **A** — API/БД Go-тесты, **U** — UI-тесты (`tests/ui/ui.test.mjs`), **E** — сквозные (`tests/ui/e2e.test.mjs`), **Р** — ручная проверка/протокол, **D** — документ.

## Общие требования (раздел 2 ТЗ)

| Требование | Экран / место | Проверка |
|---|---|---|
| Таблица участник, тур, балл с редакцией, протокол, результат, апелляция | `internal/storage/migrations/001_init.sql` | D: `er.png`, `classes.png`; A: все тесты |
| «Участник+тур» — одно действующее значение; 0 ≠ нет оценки | `score` (UNIQUE participant, round, version) | M: пустой/один; A: `TestRestartPreservesData`, `TestQuotaBorderIncluded` |
| Ключ импорта «участник+тур», повтор → существующая запись | B3 импорт | A: `TestImportRepeatAndConflict`, `TestImportRoundFilter` |
| Внешние ключи, уникальность, CHECK, `active` | `001_init.sql` | A: `TestMigrationIsIdempotentOnSnapshot` |
| История: номер, момент, профиль, объект, было/стало; порядок; нет записи при ошибке | B4 | A: `TestRollbackOnFailureInsideImport`; Р: B4 |
| Массовый набор ≥ 100 событий, детерминированный | `tools/seed` | Р: генератор seed=42 |
| Время с часовым поясом | все таблицы | A: вывод `+00:00`; миграция 010 |

## Функциональные требования

| Код | Требование | Экран | Проверка |
|---|---|---|---|
| Ф-01 | Таблица соревнования, разбор, ввод, история (B1–B4) | B1–B4 | U: B-успех, B-отказ; E: П-07 |
| Ф-02 | Матрица пропусков, публикация после закрытия всех ячеек | B3 | A: `TestImportInvalidRejectedAndRolledBack`; Р: B3 |
| Ф-03 | Предпросмотр без записи, повторное чтение при подтверждении | B3 | A: `TestStaleVersionRejected`; E: Ф-25 |
| Ф-04 | Правило V1 (место = 1 + число строго больших) | `internal/ranking` | M: `TestPlacesV1` (6 случаев A, B, C, пустой, один, все равны) |
| Ф-05 | Правило V2 (различные лучшие результаты), версия правила в протоколе | протокол | M: `TestPlacesV2` (9 случаев: Повтор A, D, B, C и др.); A: `rule_version` |
| Ф-06 | Апелляция → пересчёт → новая редакция протокола; повтор запрещён | A3–A4, B2, C2 | A: `TestStaleVersionRejected`, `TestStaleScoreVersionAtDecision`; E: П-07 |
| Ф-07 | Квота финала, равенство на границе, выбывшие по кодам | C3 | A: `TestQuotaBorderIncluded`, `TestFinalistsApplyTwiceRejected` |
| Ф-08 | Импорт CSV: предпросмотр, ошибки, откат, повтор, конфликт, журнал, тур | B3 | A: `TestImportInvalidRejectedAndRolledBack`, `TestImportRepeatAndConflict`, `TestImportRequiresChairman`, `TestImportRoundFilter`; файлы `input.csv`, `invalid.csv` |
| Ф-09 | Сводка «до/после», сохранение отбора, выгрузка report.csv | C4, B3 | E: П-12; A: `/api/summary*` |
| Ф-10 | A1–A4: свои баллы, протокол, апелляция, решения | A1–A4 | U: A-успех, A-отказ; E: П-07 |
| Ф-11 | Диаграмма «предложенная/подтверждённая сумма», чужие недоступны | A2 | U: A-успех; Р: A2 |
| Ф-12 | Форма апелляции: код, тур, предложенный балл, основание | A3 | U: A-отказ; E: П-07 |
| Ф-13 | Черновики, исправление как новая редакция, двойное нажатие | A3, A4 | E: П-08; A: `TestCommandReplayAndConflict` |
| Ф-14 | C1–C4: обезличенные работы, заседание, финалисты, изменения | C1–C4 | U: C-успех, C-отказ; E: П-07, Ф-25 |
| Ф-15 | Два заключения с разными кодами; расхождение → председатель | C2 | A: `TestJuryOpinions`; Р: C2 |
| Ф-16 | Линия проходного балла с равными; сравнение редакций по кодам | C3 | A: `TestCompareFinalistSets`; Р: C3 |
| Ф-17 | «Утвердить решение жюри» нельзя применить дважды | C3 | A: `TestFinalistsApplyTwiceRejected` |
| Ф-18 | Границы проектов: свои папки/запуски, БД только через API | `api`, `client-*` | D: `architecture.png`; Р: запуск 4 процессов |
| Ф-19 | HTTP API, `commandId`, время с поясом | `api/main.go` | A: `TestCommandReplayAndConflict`; E: П-08 |
| Ф-20 | `caseId`/`version`/`commandId`, ожидаемая версия, права, диагностика | B «Диагностика», все | A: `TestStaleVersionRejected`, `TestProfileRights`; Р: `/api/diagnostics` |
| Ф-21 | Карта переходов и макеты | `docs/ui-map-*.png`, `screen-g1..g8.png` | D (V1); макеты V2 — добавить скриншоты |
| Ф-22 | Навигация, поиск/сортировка/страницы, ввод, состояния, доступность, окна | A, B, C | U: 6 проверок; Р: 1024×768, клавиатура |
| Ф-23 | Демонстрация без подстановки, 2 окна, нагрузка | все | Р (протокол вручную) |
| Ф-24 | П-07…П-12, отказы П-05, П-06 | — | E: П-07, П-08, П-12, Ф-25; A: П-05, П-06, П-09, П-10; П-11 — Р |
| Ф-25 | Устаревшее основание, обновить основание | C2 | E: Ф-25; A: `TestStaleScoreVersionAtDecision` |
| Ф-26 | Контрольный дефект, Delve, тест до/после | `docs/f26_defect.md`, `api/order_test.go` | A: `TestPreviewKeepsRegistrationOrder`; D: `f26_defect.md` |
| Ф-27 | ≥ 30 автоматических проверок | `*_test.go`, `tests/ui` | 32 Go (15 модульных подтестов + 17 API/БД) + 6 U + 4 E = 42 сценария |
| Ф-28 | Инспекция кода, две сборки | `docs/f28_inspection.md` | D + Р: две сборки |
| Ф-30 | Архив V1+V2, README, отчёт | корень архива | D + Р |

## Приёмочные сценарии

| Код | Проверка |
|---|---|
| П-01 | Р (V1, `evidence/k2.md`) |
| П-02 | E: П-07; A: Ф-06 |
| П-03 | A: `TestQuotaBorderIncluded` |
| П-04 | A: импорт CSV (4 теста) |
| П-05 | A: `TestRollbackOnFailureInsideImport` |
| П-06 | A: `TestRejectedAppealDoesNotChangeProtocol` |
| П-07 | E: П-07 |
| П-08 | E: П-08 |
| П-09 | A: `TestCommandReplayAndConflict` |
| П-10 | A: `TestStaleVersionRejected`; Р: два окна |
| П-11 | Р: снимок V1 + API/B/C после миграций |
| П-12 | E: П-12 |
