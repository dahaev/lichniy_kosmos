---
paths:
  - "frontend/**"
  - "docs/frontend/**"
  - "e2e/**"
  - "assets-src/**"
---

# Процесс экрана

Перенос `.cursor/rules/frontend-screen-workflow.mdc` (обе версии должны совпадать по смыслу). Полное описание — `docs/architecture/ARCHITECTURE_MVP_v2.md` §25; skills — `.claude/rules/frontend-skills.md`.

Каждый экран ведёт журнал `docs/frontend/screens/SCR-XX.md` по шаблону `docs/frontend/screens/README.md`. Не переходи к следующей стадии, не закрыв артефакт текущей.

| # | Стадия | Skill | Артефакт |
|---|---|---|---|
| 0 | Спецификация: SCREEN_SPEC, DESIGN_SYSTEM, MOTION_SPEC, FRONTEND_ACCEPTANCE, эталон; запросы `search.py`; план-проход | `ui-ux-pro-max`, `frontend-design` | Журнал: состояния, каркасы, противоречия |
| 1 | Интерфейс на токенах, все состояния (loading/empty/error/disabled/focus), адаптивность, доступность | `frontend-design`, `ui-ux-pro-max`, craft-floor `impeccable` | Экран на моках MSW |
| 2 | Motion по MOTION_SPEC; reduced motion; сцена — через параметры `scene/compositions.ts` | `emil-design-eng` | Motion-таблица в журнале |
| 3 | Сравнение с эталоном: детерминированные снимки 1440×900, 390×844, 768×1024, 1920×1080; рядом + наложение; опорные точки ±2% viewport | `impeccable comp-spec/comp-diff` (если есть движок) или стенд `make visual` (`e2e/visual/output/`) | `e2e/visual/`, отклонения в журнале |
| 4 | Независимое ревью: critique двумя изолированными подагентами (без контекста автора) + детектор; motion-ревью Before / After / Why | `impeccable`, `emil-design-eng` | Снимок в `.impeccable/critique/` |
| 5 | Исправления по снимку critique | `impeccable polish` и точечные команды | Закрытый снимок critique |
| 6 | Тесты и приёмка: Vitest, Playwright E2E, axe, клавиатура, reduced motion, fallback без WebGL, бюджеты; демонстрация владельцу | — | «Утверждено владельцем» с датой |

## Подагенты (решение 35)

Стадия 4 выполняется в Claude Code двумя изолированными подагентами: каждый получает только путь к экрану, спецификации и эталону, без журнала автора и без права менять файлы. Если подагентов меньше двух, движок `impeccable` не установлен или ревьюер видел контекст автора — отчёт помечается **DEGRADED** и приёмкой не считается.

## Инварианты

- Текст — только DOM, никогда не в canvas. Анимируются `transform`, `opacity`, `filter`, `clip-path`.
- Анимация не блокирует ввод; фокус переносится в начале перехода.
- Реальные статусы сервера не подменяются анимацией; процентов прогресса нет.
- Моки соответствуют `api/openapi.yaml`; эндпоинт сначала появляется в контракте.
- Фикстуры и снимки — только синтетические данные.
- Эталон `docs/frontend/references/hero-approved.png` не редактируется и не используется как production-ассет; для сравнения — производный кадр без рамки и нижней панели.
- Принятые экраны (SCR-06 V2 — решение 30, SCR-07 — решение 33) не меняются без нового решения владельца; это касается визуала, CSS, SVG, WebGL, анимаций и `src/chart/`.

## Definition of Done

Все состояния есть; стадии 0–6 закрыты; critique не DEGRADED и без P0/P1; E2E, axe, reduced motion, fallback и бюджеты зелёные; отклонения от эталона приняты; для V1, V2, V3, 11 и 12 — утверждение владельца. Зелёные тесты без утверждения не означают готовность.
