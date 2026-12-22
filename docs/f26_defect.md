# Ф-26. Контрольный дефект: потеря порядка регистрации после ранжирования

## Копия
C:\olympiad_f26 — копия проекта (robocopy без .git, node_modules, *.db).

## Вход
Участники U1 (order_num 1), U2 (2), U3 (3); тур R1 (max 10);
баллы: U1 = 9, U2 = 10, U3 = 5.

## Ожидание (исправная версия)
POST /api/protocol/preview → complete в порядке регистрации:
U1 total 9 place 2; U2 total 10 place 1; U3 total 5 place 3.
Тест TestPreviewKeepsRegistrationOrder — PASS.

## Дефект
В PreviewProtocol добавлена сортировка результата:
sort.SliceStable(preview.Complete, func(i, j int) bool {
    return preview.Complete[i].Place < preview.Complete[j].Place
})

## Наблюдение (Delve)
Сборка: go test -c -gcflags "all=-N -l" -o api.test.exe ./api; dlv exec .\api.test.exe.
Точка останова internal/storage/protocol.go:111 (до сортировки) и :115 (после).
До сортировки (строки 111, кадр PreviewProtocol):
  completeParticipants = [U1 OrderNum 1, U2 OrderNum 2, U3 OrderNum 3]
  preview.Complete = [U1 Total 9 Place 2, U2 Total 10 Place 1, U3 Total 5 Place 3]
После sort.SliceStable (строка 115):
  preview.Complete = [U2 Total 10 Place 1, U1 Total 9 Place 2, U3 Total 5 Place 3]
Тест TestPreviewKeepsRegistrationOrder — FAIL:
"позиция 0: получили U2 место 1, ожидали U1 место 2".

## Гипотеза
Расчёт мест корректен (PlacesV2: 2, 1, 3), но отсортированный по местам список
передан в результат, из-за чего порядок регистрации потерян. По контракту
Ф-04/Ф-03 порядок участников в списке задаёт регистрация, сортировать его нельзя.

## Причина
Лишний шаг сортировки между расчётом мест и формированием preview.

## Исправление
Удалён блок sort.SliceStable и импорт sort.
TestPreviewKeepsRegistrationOrder — PASS.
Эквивалентный тест в основном проекте (api/order_test.go) — PASS.

## Вывод
Один и тот же тест падает до исправления и проходит после; дефект локализован
отладчиком до строки сортировки.