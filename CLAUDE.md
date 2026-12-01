# CLAUDE.md

«Личный космос 2.0» — новый проект с нуля: Go (модульный монолит) + Vue 3 / TypeScript strict + PostgreSQL 18. Документация, интерфейс и отчёты — на русском. Основной инструмент — Claude Code; совместимость с Cursor (`AGENTS.md`, `.cursor/rules/`) сохраняется.

@AGENTS.md

## Продуктовый принцип

«Основная ценность продукта — визуал, motion design, персональная текстовая интерпретация и эмоциональный пользовательский опыт. Технические решения должны обеспечивать корректность и надёжность MVP без избыточного усложнения. Приоритет — работающий пользовательский сценарий».

## Текущий этап — интеграционный MVP (решения 38–47)

- Цель — полностью работающий путь на реальном backend и PostgreSQL; порядок — ARCH §23.3. Отдельного подготовительного этапа нет.
- Всё в backend — по-настоящему, кроме провайдера LLM: текст даёт `MockProvider` (реалистичный `Reading` по §13.5 и готовые PNG-иллюстрации, сценарии успеха, задержек, ошибок и повторов; §13.9). Интерфейс провайдера — один, простой, заменяемый.
- Claude API (подключение, модель, SDK, промпты) — только после приёмки MVP; сейчас не начинать.
- Приёмка: визуал, motion, переходы, мобильная версия, ожидание, реальная карта, длинные тексты, PDF.
- Без математических исследований, оптимизаций и техулучшений, если они не блокируют MVP. Визуальные решения и правила ASTRO-02 не менять.

## Источники истины (по приоритету)

1. `docs/PROJECT_DECISIONS.md` — решения владельца; перекрывают всё остальное.
2. `docs/architecture/ARCHITECTURE_MVP_v2.md` — архитектура; «§5.1a», «§13.3» в коде и коммитах ведут сюда. Порядок срезов — §23, процесс экрана — §25, открытые вопросы — §22.
3. `docs/frontend/{SCREEN_SPEC_MVP_v2,DESIGN_SYSTEM,MOTION_SPEC,FRONTEND_ACCEPTANCE}.md`, журналы `docs/frontend/screens/SCR-XX.md`.
4. `api/openapi.yaml` — контракт frontend ↔ backend.
5. `docs/product/PRODUCT_MVP_SCOPE_v1.md`, затем `docs/legacy/*` — только справка о старом поведении.

Противоречие фиксируй (журнал экрана или вопрос владельцу), а не разрешай молча.

## Границы полномочий

- Утверждённые решения, архитектуру, контракт и принятые экраны (SCR-01…07; SCR-06 V2 — решение 30) не менять без нового решения владельца. Зелёные тесты не означают утверждения.
- Не делать commit, push, merge, rebase и переключение веток без явной команды владельца.
- Не трогать legacy-production, живую БД, реальные коды и данные клиентов.
- Подагенты — только для изолированного ревью, critique и тестирования (решение 35); они не меняют файлы без поручения.

## Экономия контекста

- Не перечитывать репозиторий и документацию целиком: открывать нужный раздел (`grep -n "^## "`, затем `sed -n`).
- Skills подключать только при задаче, которой они соответствуют (`.claude/rules/frontend-skills.md`).
- Длинные логи не выводить: фильтровать до ошибок и итогов.

## Команды

Всё через `make` из корня (`make help`); Makefile берёт `.env`, иначе `.env.example`.

```bash
make deps tools          # go mod download, npm ci (frontend/, e2e/), golangci-lint в ./bin
make fe-dev              # Vite + MSW, без backend: http://127.0.0.1:5173
make dev-up migrate run  # PostgreSQL 127.0.0.1:55432 + Mailpit, миграции, API :8080
make fe-dev-api          # Vite без MSW, всё на реальном backend (интеграционный стенд)
make places-sample       # образец справочника мест (places-download places-import — полный GeoNames)
make fe-dev-intake       # анкета на реальном backend, остальное на MSW (:5173)
make dev-codes N=3       # выпустить тестовые коды в dev-БД (только local/test)
make lint test           # golangci-lint (+depguard) и Go-тесты с -race
make test-integration    # + PostgreSQL-тесты (нужен make dev-up)
make gen check-gen       # frontend/src/api/schema.d.ts из api/openapi.yaml
make fe-lint fe-typecheck fe-test fe-build
make e2e e2e-prod visual # Playwright smoke, prod-сборка, снимки 4 viewport
make ci                  # всё из CI, кроме интеграционных и Docker
```

Одиночные тесты:

```bash
cd backend && go test -race -run TestModuleGraph ./internal/archtest/
cd frontend && npx vitest run src/scene/tween.spec.ts -t "<имя>"
cd e2e && npx playwright test --project=smoke smoke/intake.spec.ts
```

## Backend: инварианты

- Модуль `github.com/dahaev/lichniy_kosmos/backend`; бинарник `cmd/cosmos` (`serve | migrate up|status | version`). `internal/app` — composition root; весь HTTP — в `internal/httpapi`; инфраструктура — `internal/platform`.
- У каждого модуля своя схема PostgreSQL, пишет только в свои таблицы; миграции goose в `backend/migrations/`.
- Граф модулей ацикличен и проверяется дважды: depguard (`backend/.golangci.yml`) и `internal/archtest/graph_test.go`. Новый межмодульный импорт — только по §5.1a и в обеих проверках.
- `astro` — чистые функции без I/O; `generation` не знает `orders/access/results`; `access` не импортирует `orders`; интерфейсы — у потребителя; межмодульные транзакции — `platform/postgres.WithTx`; без глобальных синглтонов, `init()` и колбэков.
- Платный вызов ИИ с неизвестным исходом не повторяется (§13.3, шаг → `needs_review`). Статус заказа выводится из шагов генерации (§13.6).

## Контракт API

Порядок: `api/openapi.yaml` → `make gen` → обработчик в `httpapi` → MSW-мок в `frontend/src/mocks/`. Ответы Go проверяет `httpapi/contract_test.go`, моки — `frontend/src/test/openapi.ts`. Ошибки — RFC 9457 `application/problem+json` со стабильным `code`. `schema.d.ts` руками не править. Изменение контракта — только по согласованию с владельцем.

## Frontend: инварианты

- Одна Three.js-сцена; экраны меняют её через композиции `scene/compositions.ts`.
- Текст только в DOM; анимируются только `transform`, `opacity`, `filter`, `clip-path`; анимация не блокирует ввод и не подменяет статусы сервера.
- MSW только при `VITE_API_MOCKS=1`; `check:bundle` не пускает моки в `dist/`. Фикстуры — только синтетика.
- Гостевой черновик — только `sessionStorage`; шаги `/create?step=…`, данные в URL не попадают.
- Процесс экрана и skills — `.claude/rules/frontend-screen.md`, `.claude/rules/frontend-skills.md` (подгружаются по путям).

## Прочее

- Отчёты по срезам — `docs/reports/`; журналы экранов — `docs/frontend/screens/`.
- Астрономическое ядро — `backend/internal/astro/{natal,ephemeris,houses}` (ASTRO-02); эталоны — `backend/testdata/{ephemeris,houses,charts}`, golden-карты обновляются `go test ./internal/astro/natal -run TestGoldenCharts -update`; правила — `.claude/rules/backend-astro.md`.
- `assets-src/` — мастер-файлы (Git LFS); `*.temp-not-for-production.*` — временные.
- Production: `deploy/compose.yaml`, `deploy/Dockerfile`, runbook `deploy/ops/README.md`.
