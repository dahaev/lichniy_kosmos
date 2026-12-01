# Vendored skills — происхождение и локальные изменения

Каноническая копия skills проекта — `.claude/skills/` (решение 34). `.agents/skills/<name>` — относительные симлинки на неё для Cursor; отдельных копий нет.

Источник и upstream-коммит каждого skill — в `skills-lock.json`. Поле `computedHash` там описывает **исходную upstream-копию** на момент установки, а не текущее содержимое каталога: skills с локальными изменениями ниже от upstream отличаются, и повторная проверка или обновление их перезапишут. Версии skills не обновляются без решения владельца; установщики и сетевые скрипты skills не запускаются.

## Локальные изменения

### impeccable — upstream `pbakaus/impeccable` 4.12.1, commit `d0a9235405a0e7878f6dc674679806d580fd5d8e`, движок 0.1.33 (`scripts/VERSION`)

Изменено 01.12.2026:

1. Ссылки `.agents/skills/impeccable/scripts/…` заменены на `.claude/skills/impeccable/scripts/…` в `SKILL.md`, `reference/*.md` и `agents/*.toml` (24 файла). Раньше они указывали на старую копию 4.8.2.
2. `scripts/impeccable` и `scripts/impeccable.cmd` (блоки с пометкой `LOCAL CHANGE`):
   - кэш движка по умолчанию — `<корень проекта>/.impeccable-home` (в `.gitignore`), а не `~/.impeccable` (решение 18);
   - движок из `~/.impeccable/bin` используется только при явном `IMPECCABLE_USE_USER_HOME=1`;
   - автоматическое скачивание отключено: без движка запускатель завершается с кодом 127 и сообщением DEGRADED; скачивание возможно только с явным `IMPECCABLE_ALLOW_DOWNLOAD=1` и после разрешения владельца. Проверка контрольных сумм upstream не менялась.

### web-typography — upstream `simongonzalezdc/web-typography-skill`, commit `37d817f8…` (см. lock)

Содержимое не менялось. Файлы `.fl4write.yaml` (конфиг внешнего review-бота автора) и `scripts/install-codex-skill.sh` (установщик) исключены из Git через `.gitignore` и не используются.

### ui-ux-pro-max

Содержимое не менялось. Скрипт обновления каталога шрифтов с `--live` (требует `GOOGLE_FONTS_API_KEY`) в проекте не используется; ключ не настраивается.

## Без изменений

`emil-design-eng`, `frontend-design`, `threejs-animation`, `threejs-fundamentals`, `threejs-performance`, `threejs-shaders` — как установлены из upstream (коммиты в lock).
