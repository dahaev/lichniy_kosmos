---
paths:
  - "backend/internal/astro/**"
  - "backend/testdata/ephemeris/**"
---

# Backend: astro

Нормативные источники (читать нужный раздел, не целиком):

- ARCH `docs/architecture/ARCHITECTURE_MVP_v2.md` §12.1 (продуктовые правила `natal/2`, Q4 — решение 37), §12.5 (открытые уточнения Q4-a…Q4-d), §12.2 (время и tz), §12.3 (пакеты `astro/natal`, `astro/ephemeris`), §12.4 (итог ASTRO-01).
- `docs/architecture/ASTRO_01_EPHEMERIS_SPIKE.md` §8 (утверждённые решения), §9 (требования к production-переносу), §10 (риски).
- Контракт `Chart` в `api/openapi.yaml` (`ChartBody`, `ChartAspect`, `ChartWarningCode`).

## Правила

- Правила карты, не утверждённые в Q4, не реализуются по догадке. Применённые в ASTRO-02 уточнения Q4 и пороги — ARCH §12.5 (врезка ASTRO-02) и `docs/reports/ASTRO_02_IMPLEMENTATION_REPORT.md`.
- `astro` — чистые функции: без I/O, БД, `net/http`, `platform` и других доменов. Импорты внутри `internal/astro/...` разрешены; depguard `astro-is-pure` сужается точечно вместе с первым production-пакетом, не глобально.
- Интерфейс `Ephemeris` объявлен в `astro/natal`; адаптер движка — в `astro/ephemeris` и использует только разрешённую поверхность API (ASTRO-01 §9). `ObserverState`, `Set*`, `Reset`, `StateProvider` запрещены; прогрев Плутона — в конструкторе.
- Округление 0.0001° — только при сериализации `Chart`; внутренние расчёты с полной точностью (ASTRO-01 §8 п. 3).
- Golden-тесты Horizons работают без сети, допуски численные, не побитовые; эталон обновляется только новой выгрузкой Horizons с записью в `provenance.json`.
- Сохранённые карты автоматически не пересчитываются.
- PoC ASTRO-01 перенесён и удалён (ASTRO-02). Сетевые утилиты Horizons и Swiss Ephemeris в production-дерево и `go.mod` не попадают; эталон домов готовится офлайн `backend/testdata/houses/gen_swisseph.py`.
- depguard: `astro-is-pure` (вкл. тесты) и `astro-dependencies` (production: stdlib, `astronomy-go`, `internal/astro`).
