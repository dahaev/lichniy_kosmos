# Эталон JPL Horizons

Набор ASTRO-01 (196 моментов × 10 тел, 1900–2030, DE441, `QUANTITIES=31`, время TT) — только ответы Horizons, без значений, посчитанных проверяемой библиотекой. Параметры запросов и SHA-256 ответов — `provenance.json`; методика — `docs/architecture/ASTRO_01_EPHEMERIS_SPIKE.md` §4.

Используется тестами `internal/astro/ephemeris` без сети.

Обновление — только новой выгрузкой Horizons с новой записью в `provenance.json`. Сетевая утилита загрузки (`cmd/horizons`) и выбор моментов (`cmd/epochs`) жили в PoC `backend/internal/astro/spike/astro01`, удалённом при переносе в ASTRO-02; их исходники доступны в истории git (коммит `9826526`). В production-дерево `internal/astro` они не переносятся (ASTRO-01 §9).
