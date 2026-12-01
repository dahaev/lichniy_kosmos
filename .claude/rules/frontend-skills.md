---
paths:
  - "frontend/**"
  - "docs/frontend/**"
  - "e2e/**"
  - "assets-src/**"
---

# Frontend skills

Перенос `.cursor/rules/frontend-skills.mdc`. Для Claude Code источник skills — `.claude/skills/<name>/` (решение 34); `.agents/skills/` остаётся для Cursor. Подключай skill только когда задача ему соответствует; перед использованием прочитай его `SKILL.md`. Не придумывай команды — только перечисленные здесь или в самом skill.

## Приоритет

1. `docs/frontend/references/hero-approved.png` (эталон) и `docs/PROJECT_DECISIONS.md`, включая принятые экраны.
2. SCREEN_SPEC_MVP_v2, DESIGN_SYSTEM, MOTION_SPEC, FRONTEND_ACCEPTANCE.
3. Советы skills. Совет, противоречащий п. 1–2, не применяется; противоречие записывается в журнал `docs/frontend/screens/SCR-XX.md` (ARCH §1.1, C10–C17).

## Какой skill когда

| Задача | Skill | Как |
|---|---|---|
| Визуальный экран: план и сборка | `frontend-design` | Проход 1: токены + ASCII-каркас по viewport + сверка с брифом. Проход 2: сборка. Анти-шаблоны — проверка, а не повод менять элементы эталона |
| UX, типографика, компоненты, адаптивность, доступность | `ui-ux-pro-max` | `python3 .claude/skills/ui-ux-pro-max/scripts/search.py "<запрос>" --domain <ux\|typography\|color\|landing\|web>`; стек `--stack vue`, для сцены `--stack threejs`; чек-листы `references/quick-reference.md`, `references/pro-rules.md` |
| Motion, переходы, микровзаимодействия | `emil-design-eng` | Решения об анимации, easing, длительности; ревью — только таблица Before / After / Why |
| Независимое ревью и полировка | `impeccable` | `critique` → `polish`; точечно `typeset`, `layout`, `adapt`, `harden`, `clarify`, `optimize`, `audit`. Перед правкой UI — `reference/craft-floor.md` |
| Three.js-сцена, шейдеры, производительность | `threejs-*` | Только справка по API; композиции и тайминги — из MOTION_SPEC и `scene/compositions.ts` |
| Типографика текста | `web-typography` | Только проверка; шрифты и шкала — из DESIGN_SYSTEM |

## impeccable: фактическое состояние

- Запускатель `scripts/impeccable` локально изменён (`.claude/skills/NOTICE.md`): кэш движка — `.impeccable-home/` в корне проекта, автоматического скачивания нет. Без движка он завершается с кодом 127 — это DEGRADED, а не повод ставить движок. `IMPECCABLE_ALLOW_DOWNLOAD=1` — только по разрешению владельца.
- Без движка `context` / `detect` / `comp-spec` / `comp-diff` / `critique-storage` не работают: используй `reference/*.md` вручную и помечай critique как DEGRADED.
- `DESIGN.md` — производный документ; нормативен DESIGN_SYSTEM.md.

## Запрещено без явного запроса владельца

- `impeccable`: `new-work` / `shape` с новым направлением, `bolder`, `overdrive`, `generate`, `live` с альтернативными мирами.
- `ui-ux-pro-max`: `--persist`, `--output-dir` (второй источник истины), домены `gsap` и `react`.
- GSAP и копирование React-примеров: принципы переносятся на `motion-v` и CSS.
- Правило «< 300 мс» из `emil-design-eng` — только для элементов управления; сцены и переходы следуют MOTION_SPEC.
- Скрипты установки и обновления skills (`install-*.sh`, `impeccable update`).
- Использовать `hero-approved.png` как production-ассет.
