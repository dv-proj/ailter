# Ailter
[English version](README.md)

[![Go Tests](https://github.com/dv-proj/ailter/actions/workflows/go-test.yml/badge.svg)](https://github.com/dv-proj/ailter/actions/workflows/go-test.yml)
[![Release](https://img.shields.io/github/v/release/dv-proj/ailter)](https://github.com/dv-proj/ailter/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Локальный прокси, который не пускает ваши секреты и персональные данные в запросы к ИИ.**

Ailter стоит между ИИ-агентом для кодинга (Claude Code, Codex CLI, Aider, OpenCode, Cline, ваш собственный скрипт) и API провайдера. Перед тем как запрос покинет машину, он заменяет email, телефоны, API-ключи, приватные ключи, номера карт и другие чувствительные значения на плейсхолдеры, а в ответе возвращает оригиналы на место. Модель никогда не видит настоящих значений, а агент работает так, будто ничего не произошло.

```
agent ──► ailter (127.0.0.1:8787) ──► provider API
```

```
вы пишете:          Напиши ivan.petrov@example.com, позвони +7 916 123-45-67
провайдер получает: Напиши [EMAIL_1], позвони [PHONE_1]
вы читаете:         ответ, в котором ivan.petrov@example.com и +7 916 123-45-67 снова на месте
```

- **Один бинарник**, без рантайма и прав администратора. Linux, macOS и Windows, `amd64` и `arm64`.
- **В агенте меняется только базовый URL.** API-ключ остаётся в агенте и проходит насквозь.
- **Безопасно попробовать**: режим `dry_run` пересылает исходный запрос и только пишет в лог, что было бы скрыто.
- **Стриминг работает**: плейсхолдеры, разрезанные между SSE-событиями, тоже восстанавливаются (Anthropic Messages, OpenAI Chat Completions и Responses).
- **Ваши правила**: имена, компании и внутренние хосты через литералы и шаблоны `custom`.
- **Видно, что он работает**: необязательная страница статуса на loopback-порту (состояние и счётчики по каждому upstream, выключена, пока не задан `status_listen`) и необязательный значок в трее для рабочих столов Windows и Linux с той же сводкой.

Он находит API-ключи и токены, приватные ключи, `user:pass` в URL, email, телефоны, банковские карты (Луна), IBAN, IP-адреса, российские паспорта, СНИЛС и ИНН, а также секреты в JSON-полях вроде `password` или `apiKey`. Полный список в [руководстве](docs/MANUAL.ru.md#сущности).

## Установка

Выберите строку для своей системы. Оба скрипта скачивают релиз, проверяют его SHA-256, устанавливают для текущего пользователя и в конце спрашивают, запускать ли ailter в фоне при входе в систему (по умолчанию: нет).

**Windows (PowerShell):**

```powershell
irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.ps1 | iex
```

**Linux и macOS:**

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.sh | sh
```

Задайте `AILTER_AUTOSTART=1`, чтобы заранее ответить "да", или `AILTER_AUTOSTART=0`, чтобы вопрос не задавался. Скрипты также предлагают значок в трее (`AILTER_TRAY=1` или `0`).

Другие способы, каждый описан в руководстве:

- [Установщик Windows (`setup.exe`)](docs/MANUAL.ru.md#установщик-setupexe) с флажками для PATH и запуска при входе
- [Архив zip для Windows](docs/MANUAL.ru.md#архив-zip)
- [Архив для Linux и macOS (`tar.gz`)](docs/MANUAL.ru.md#архив-targz)
- [`go install` (любая ОС)](docs/MANUAL.ru.md#go-любая-ос)
- [Сборка из локальной копии](docs/MANUAL.ru.md#из-локальной-копии)

Проверка: `ailter version`.

## Быстрый старт

```bash
ailter -upstream https://api.anthropic.com
```

Затем направьте агента на прокси вместо провайдера:

```bash
ANTHROPIC_BASE_URL=http://127.0.0.1:8787 claude
```

Для других агентов и провайдеров (Codex CLI, Aider, Z.ai, OpenCode, Cline) см. [Подключение агентов](docs/MANUAL.ru.md#подключение-агентов). О запуске в фоне см. [Работа в фоне](docs/MANUAL.ru.md#работа-в-фоне).

Не уверены, что будет скрыто? Сначала попробуйте на файле, ничего никуда не отправляется:

```bash
ailter scan -show notes.md
```

Или посмотрите на реальный трафик, не меняя его: `AILTER_MODE=dry_run ailter -upstream ...`, затем прочитайте лог.

После включения `status_listen` (например `"status_listen": "127.0.0.1:8786"`) проверьте, что он работает и что уже сделал:

```bash
curl http://127.0.0.1:8786/_ailter/status
```

Установщики также предлагают значок в трее (`ailter-tray`) с той же сводкой: зелёный при работе, серый при остановке, янтарный в `dry_run`. См. [Порт статуса и значок в трее](docs/MANUAL.ru.md#порт-статуса-и-значок-в-трее).

## Конфигурация

Для старта конфиг не нужен. Файл конфигурации - это JSON-объект с именованными конфигами, и один процесс обслуживает все (по порту на каждый):

```json
{"default": {"upstream": "https://api.z.ai", "modules": {"token": "block"}}}
```

Настройки берутся в порядке приоритета: флаги, окружение, файл конфигурации, встроенные значения по умолчанию. Файл - это `-config`, затем `AILTER_CONFIG`, затем пользовательский файл (`%APPDATA%\ailter\config.json` в Windows, `~/.config/ailter/config.json` в остальных системах). Порт статуса и значок в трее работают, когда ailter запущен от конфиг-файла; одного ailter на пользователя достаточно, несколько upstream кладите в один файл.

| Флаг | Переменная | Поле конфига |
|---|---|---|
| `-config` | `AILTER_CONFIG` | - |
| `-listen` | `AILTER_LISTEN` | `listen` |
| `-upstream` | `AILTER_UPSTREAM` | `upstream` |
| `-mode` | `AILTER_MODE` | `mode` (`enforce` или `dry_run`) |
| `-log-level` | `AILTER_LOG_LEVEL` | `log.level` |
| `-status-listen` | `AILTER_STATUS_LISTEN` | `status_listen` (порт статуса, по умолчанию выключен) |

Каждый детектор можно перевести в `redact`, `block` (отклонить запрос с кодом 403) или `off`. Проверить файл можно командой `ailter serve -check -config file.json`, а откуда взято каждое значение, покажет `-explain`.

Всё остальное (примеры, таблица сущностей, свои имена и хосты, несколько конфигураций в одном файле, прокси и VPN, логи и аудит, ограничения) начинается с раздела [Конфигурация в руководстве](docs/MANUAL.ru.md#конфигурация).

## Документация

- [Руководство](docs/MANUAL.ru.md) ([in English](docs/MANUAL.md)): установка, использование, конфигурация, удаление, разработка, известные проблемы.
- [Спецификация](docs/SPEC.md) (только на английском): архитектура, значения по умолчанию и приёмочные тесты.

## Обновление

Выполните ту же команду установки ещё раз. Фоновая служба или задача при входе сохраняется и перезапускается с новым бинарником. Горячей перезагрузки нет, поэтому после правки конфига перезапустите вручную запущенный экземпляр. Другие способы установки: [Обновление](docs/MANUAL.ru.md#обновление).

## Удаление

Windows: Параметры, Приложения, ailter (установщик) или `uninstall.ps1`. Linux и macOS: `uninstall.sh`, который также останавливает и удаляет фоновую службу. Ваш конфиг и логи остаются. Все варианты, включая ручное удаление и `go install`: [Удаление](docs/MANUAL.ru.md#удаление).

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.sh | sh
```

## Разработка

Go 1.24, [Task](https://taskfile.dev) для типовых команд (`task --list`), тесты с `-race`, `golangci-lint`, тесты под Windows из WSL и релизы по тегу. Новая сущность - это один Go-файл плюс запись в каталоге. Подробности: [Разработка](docs/MANUAL.ru.md#разработка).

## Лицензия

MIT, см. [LICENSE](LICENSE).
