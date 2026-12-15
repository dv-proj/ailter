# Руководство Ailter
[English version](MANUAL.md) | [Назад к README](../README.ru.md)

Локальный фильтрующий прокси для ИИ-агентов для кодинга и любых других клиентов, совместимых с Anthropic или OpenAI (Claude Code, Codex CLI, Aider, OpenCode, Cline, ваши собственные скрипты). Он вырезает персональные данные и секреты из тел запросов до того, как они покинут машину, и восстанавливает оригиналы в ответах.

```
client ──► AIlter (127.0.0.1:8787) ──► upstream API
```

Полное описание архитектуры, значений по умолчанию и приёмочных тестов находится в [docs/SPEC.md](SPEC.md) (спецификация написана на английском). Это руководство - полное описание для пользователя; полные подробности в спецификации.

## Содержание

- [Установка](#установка)
  - [Windows](#windows)
    - [Установщик (setup.exe)](#установщик-setupexe)
    - [Скрипт PowerShell](#скрипт-powershell)
    - [Архив zip](#архив-zip)
  - [Linux и macOS](#linux-и-macos)
    - [Скрипт](#скрипт)
    - [Архив (tar.gz)](#архив-targz)
  - [Go (любая ОС)](#go-любая-ос)
    - [Linux и macOS](#linux-и-macos-1)
    - [Windows](#windows-1)
    - [Из локальной копии](#из-локальной-копии)
  - [Обновление](#обновление)
  - [Проверка установки](#проверка-установки)
- [Использование](#использование)
  - [Запуск на переднем плане](#запуск-на-переднем-плане)
    - [Windows](#windows-2)
    - [Linux и macOS](#linux-и-macos-2)
    - [Go (любая ОС)](#go-любая-ос-1)
    - [Сначала пробный запуск](#сначала-пробный-запуск)
  - [Подключение агентов](#подключение-агентов)
    - [Claude Code с подпиской Claude](#claude-code-с-подпиской-claude)
    - [Claude Code с Z.ai GLM](#claude-code-с-zai-glm)
    - [ZCode с Z.ai GLM](#zcode-с-zai-glm)
  - [Работа в фоне](#работа-в-фоне)
    - [Windows](#windows-3)
    - [Linux (systemd)](#linux-systemd)
    - [macOS (launchd)](#macos-launchd)
    - [Любая ОС без менеджера служб](#любая-ос-без-менеджера-служб)
  - [Применение изменений конфига](#применение-изменений-конфига)
  - [Команды и проверка работоспособности](#команды-и-проверка-работоспособности)
  - [Порт статуса и значок в трее](#порт-статуса-и-значок-в-трее)
  - [Устранение неполадок](#устранение-неполадок)
- [Конфигурация](#конфигурация)
  - [Основы](#основы)
  - [Стартовый конфиг](#стартовый-конфиг)
  - [Примеры](#примеры)
  - [Сущности](#сущности)
  - [Скрытие приватных репозиториев и хостов](#скрытие-приватных-репозиториев-и-хостов)
  - [Скрытие имён и названий компаний](#скрытие-имён-и-названий-компаний)
  - [JSON-запросы](#json-запросы)
  - [Несколько конфигураций в одном файле](#несколько-конфигураций-в-одном-файле)
  - [Прокси и VPN](#прокси-и-vpn)
    - [Windows](#windows-4)
    - [Linux и macOS](#linux-и-macos-3)
  - [Логи и аудит](#логи-и-аудит)
    - [Файл замен (`audit.replacements`)](#файл-замен-auditreplacements)
  - [Ограничения по размеру и времени](#ограничения-по-размеру-и-времени)
  - [Ошибки](#ошибки)
- [Удаление](#удаление)
  - [Windows](#windows-5)
    - [Установщик](#установщик)
    - [Скрипт PowerShell](#скрипт-powershell-1)
    - [Zip или Go (вручную)](#zip-или-go-вручную)
  - [Linux и macOS](#linux-и-macos-4)
    - [Скрипт](#скрипт-1)
    - [Вручную](#вручную)
    - [Удаление фоновой службы](#удаление-фоновой-службы)
  - [Go (любая ОС)](#go-любая-ос-2)
  - [Файлы конфигурации, лога и аудита](#файлы-конфигурации-лога-и-аудита)
- [Известные проблемы](#известные-проблемы)
- [Ограничения](#ограничения)
- [Разработка](#разработка)
  - [Инструменты и тесты](#инструменты-и-тесты)
  - [Релизы и версии](#релизы-и-версии)
  - [Добавление сущности (код на Go)](#добавление-сущности-код-на-go)
- [Лицензия](#лицензия)

## Установка

### Windows

#### Установщик (setup.exe)

Релизы - на [странице GitHub](https://github.com/dv-proj/ailter/releases). Платформы: Linux, macOS и Windows, каждая для `amd64` и `arm64`. Контрольные суммы - в `SHA256SUMS.txt` релиза.

Скачайте `ailter_<версия>_windows_<arch>_setup.exe` (`amd64` или `arm64`) и запустите. Установка на пользователя (права администратора не нужны) в `%LOCALAPPDATA%\Programs\ailter`; установщик может добавить папку в PATH пользователя и, по желанию, запускать `ailter` при входе (то же, что `ailter install -now`). Для обновления запустите новый установщик (он сначала останавливает задачу входа, поэтому отметьте «Запускать AIlter при входе» заново). Удаление - Параметры → Приложения → AIlter; убирает и задачу, и запись в PATH.

#### Скрипт PowerShell

То же без окна установщика: скачивает zip для вашей архитектуры, проверяет контрольную сумму, распаковывает в `%LOCALAPPDATA%\ailter` и добавляет папку в PATH пользователя (права администратора не нужны):

```powershell
irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.ps1 | iex
```

Переменные: `AILTER_VERSION` (по умолчанию последняя), `AILTER_INSTALL_DIR` (по умолчанию `%LOCALAPPDATA%\ailter`), `AILTER_AUTOSTART` и `AILTER_BASE_URL` (база для скачивания релизов, по умолчанию релизы проекта на GitHub), `AILTER_NO_PATH=1` - не трогать PATH пользователя (действует и для `uninstall.ps1`). В конце скрипт спрашивает «Запускать AIlter в фоне при входе?» (по умолчанию нет); ответ «да» выполняет `ailter install -now`. `AILTER_AUTOSTART=1` отвечает «да» без вопроса (например `$env:AILTER_AUTOSTART = 1` перед командой), `AILTER_AUTOSTART=0` никогда не спрашивает. Без консоли (не интерактивный сеанс) вопрос не задаётся, выводится подсказка. Для обновления запустите снова: существующая задача запуска при входе на время обновления удаляется и затем регистрируется заново автоматически.

#### Архив zip

Скачайте `ailter_<версия>_windows_<arch>.zip` со страницы релизов.

```powershell
Expand-Archive -Force ailter_<версия>_windows_amd64.zip -DestinationPath $env:LOCALAPPDATA\ailter
$env:Path += ";$env:LOCALAPPDATA\ailter"      # для текущего сеанса; добавьте папку в PATH пользователя навсегда
ailter help
ailter install -now                         # по желанию: запуск при входе, см. «Работа в фоне»
```

### Linux и macOS

#### Скрипт

Ставит последний релиз в `~/.local/bin`, предварительно проверив контрольную сумму:

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/install.sh | sh
```

Переменные: `AILTER_VERSION` (например `1.2.0`, по умолчанию последняя), `AILTER_INSTALL_DIR` (по умолчанию `~/.local/bin`), `AILTER_AUTOSTART`, `AILTER_BASE_URL` (база для скачивания релизов, по умолчанию релизы проекта на GitHub). Если каталога нет в `PATH`, скрипт об этом скажет.

В конце скрипт спрашивает «Запускать AIlter в фоне при входе (служба systemd user / агент launchd)? [y/N]» (по умолчанию нет). Ответ читается с терминала, поэтому вопрос работает и при `curl | sh`. Ответ «да» создаёт службу, описанную в разделе «Работа в фоне»: отсутствующий `~/.config/ailter/config.jsonc` (стартовый конфиг с записью на каждого провайдера, см. «Стартовый конфиг»; лог в `~/.local/state/ailter/ailter.log` в Linux и `~/Library/Logs/ailter.log` в macOS; существующий конфиг не меняется), пользовательский unit systemd или агент launchd с абсолютным путём установленного бинарника, и запускает её. `AILTER_AUTOSTART=1` отвечает «да» без вопроса, `AILTER_AUTOSTART=0` никогда не спрашивает. Без терминала скрипт не спрашивает и выводит подсказку. Если systemd для пользователя недоступен, скрипт выводит предупреждение, а установка всё равно завершается успешно. Если служба уже есть, повторный запуск скрипта только перезапускает её с новым бинарником. При любом ответе скрипт также создаёт отсутствующий стартовый конфиг (существующий не меняется; `AILTER_REPLACE_CONFIG=1` заменяет его, см. «Стартовый конфиг»), поэтому `ailter -name anthropic` работает сразу после установки.

#### Архив (tar.gz)

`ailter_<версия>_<os>_<arch>.tar.gz`; `<os>` - `linux` или `darwin`.

```bash
tar -xzf ailter_<версия>_linux_amd64.tar.gz
sudo install ailter /usr/local/bin/        # или любой каталог из PATH
ailter help
```

- Linux: берите архив `linux`. Больше ничего не нужно.
- macOS: берите архив `darwin` (`arm64` для Apple silicon, `amd64` для Intel). Если вы скачали его в браузере, macOS может отказаться запускать файл. Один раз снимите флаг карантина: `xattr -d com.apple.quarantine ailter`. Файлам, полученным через `curl` или скрипт установки, это не нужно.

### Go (любая ОС)

Нужен Go 1.27 или новее. Одна команда ставит последнюю версию из репозитория (`@main` - ветка; тег релиза, например `@v0.5.1`, фиксирует версию).

#### Linux и macOS

```bash
go install github.com/dv-proj/ailter/cmd/ailter@main   # ставит в $(go env GOPATH)/bin, обычно ~/go/bin
export PATH="$PATH:$(go env GOPATH)/bin"    # добавьте в ~/.profile или ~/.zshrc один раз
ailter help
```

#### Windows

```powershell
go install github.com/dv-proj/ailter/cmd/ailter@main   # ставит в %USERPROFILE%\go\bin
$env:Path += ";$(go env GOPATH)\bin"         # для текущего сеанса; добавьте в PATH пользователя навсегда
ailter help
ailter install -now                      # по желанию: запуск при входе, см. «Работа в фоне»
```

#### Из локальной копии

```bash
git clone https://github.com/dv-proj/ailter.git && cd ailter && go install ./cmd/ailter
```

### Обновление

| Как установлено | Обновление |
|---|---|
| Установщик Windows | запустите новый установщик; отметьте «Запускать AIlter при входе» заново |
| Скрипт PowerShell | выполните команду `install.ps1` ещё раз (существующая задача запуска при входе восстанавливается) |
| Zip для Windows | распакуйте новый zip поверх старых файлов через `Expand-Archive -Force` (сначала остановите запущенный `ailter`) |
| Скрипт Linux / macOS | выполните команду `install.sh` ещё раз |
| Архив Linux / macOS | распакуйте новый архив и снова выполните `sudo install` |
| `go install` | выполните ту же команду `go install` ещё раз |

После обновления перезапустите фоновый экземпляр (см. [Работа в фоне](#работа-в-фоне)). Смену конфига можно применить без перезапуска, см. [Применение изменений конфига](#применение-изменений-конфига).

### Проверка установки

```bash
ailter help
ailter check-config                  # проверяет пользовательский конфиг, если он есть, иначе значения по умолчанию; добавьте -config file.jsonc для другого файла
```

## Использование

### Запуск на переднем плане

Прокси работает в терминале, пока вы не нажмёте Ctrl+C. Укажите клиенту `http://127.0.0.1:8787/api/anthropic` вместо `https://api.z.ai/api/anthropic` (путь сохраняется, заменяется только хост). Один процесс обслуживает все конфигурации файла, поэтому несколько провайдеров могут работать в одном процессе (см. [Несколько конфигураций в одном файле](#несколько-конфигураций-в-одном-файле)); при запуске только флагами используйте по экземпляру на провайдера, на разных портах.

Когда пользовательский конфиг уже существует (стартовый конфиг), `ailter` загружает его, и каждый флаг применяется ко всем его конфигам: один `-upstream` направит все на один апстрим, а `-listen` приведёт к конфликту портов. Выберите один конфиг через `-name <config>` или используйте отдельный файл через `-config`. Примеры ниже рассчитаны на отсутствие пользовательского конфига или используют `-name`.

Со стартовым конфигом `-name zai` запускает только запись Z.ai (порт 8791); без пользовательского конфига используйте `ailter -upstream https://api.z.ai` (запуск с флагами конфиг не создаёт). Запуск без конфига не указывает ни одной сущности в `modules`, поэтому ничего не фильтрует и предупреждает об этом; используйте стартовый конфиг или файл с `modules`.

#### Windows

```powershell
ailter -name zai
```

#### Linux и macOS

```bash
ailter -name zai
```

#### Go (любая ОС)

Без установки, из локальной копии репозитория:

```bash
go run ./cmd/ailter -name zai
```

#### Сначала пробный запуск

Сначала измерьте ложные срабатывания на реальном трафике, ничего не меняя в отправляемых данных. В режиме `dry_run` пересылается исходное тело; лог и файл аудита показывают, что было бы вырезано или заблокировано.

```bash
AILTER_MODE=dry_run ailter -config ~/.config/ailter/config.jsonc      # Linux и macOS
```

```powershell
$env:AILTER_MODE = "dry_run"; ailter -config $env:APPDATA\ailter\config.jsonc   # Windows
```

### Подключение агентов

Агенту нужен только другой базовый URL; API-ключ остаётся в агенте и передаётся без изменений. В стартовом конфиге (см. «Стартовый конфиг») уже есть по одной конфигурации на каждого провайдера ниже, поэтому укажите агенту базовый URL `http://127.0.0.1:<port>` плюс обычный путь. При запуске только флагами запускайте по экземпляру на upstream.

| Провайдер | Клиенты | Конфигурация (порт) | Настройка |
|---|---|---|---|
| OpenAI | Codex (API-ключ), OpenCode, Continue, Aider | `openai` (8787) | Codex: `openai_base_url = "http://127.0.0.1:8787/v1"` в пользовательском `~/.codex/config.toml`; остальные: базовый URL `http://127.0.0.1:8787/v1` (Aider: `OPENAI_API_BASE`) |
| Anthropic (Claude) | Claude Code, OpenCode, Cline, Aider | `anthropic` (8788) | `ANTHROPIC_BASE_URL=http://127.0.0.1:8788` |
| Google (Gemini) | Gemini CLI, OpenCode, Continue | `gemini` (8789) | `GOOGLE_GEMINI_BASE_URL=http://127.0.0.1:8789` вместе с `GEMINI_API_KEY` |
| DeepSeek | OpenCode, Cline, Continue, Claude Code | `deepseek` (8790) | В стиле OpenAI `http://127.0.0.1:8790`; Claude Code `ANTHROPIC_BASE_URL=http://127.0.0.1:8790/anthropic` |
| Z.ai (GLM) | OpenCode, Kilo Code, Claude Code, ZCode | `zai` (8791) | Claude Code `ANTHROPIC_BASE_URL=http://127.0.0.1:8791/api/anthropic`; В стиле OpenAI `http://127.0.0.1:8791/api/coding/paas/v4` |
| Alibaba (Qwen) | Qwen Code, OpenCode, Continue, Claude Code | `qwen` (8792) | В стиле OpenAI `http://127.0.0.1:8792/compatible-mode/v1`; В стиле Anthropic `http://127.0.0.1:8792/apps/anthropic` |
| Moonshot AI (Kimi API) | OpenCode, Claude Code (API Moonshot, модели Kimi) | `moonshot` (8793) | В стиле OpenAI `http://127.0.0.1:8793/v1`; В стиле Anthropic `http://127.0.0.1:8793/anthropic` |
| Moonshot AI (Kimi Code) | Kimi Code CLI, OpenCode, Claude Code | `kimi-code` (8794) | В стиле Anthropic `http://127.0.0.1:8794/coding/` (Claude Code: `ANTHROPIC_BASE_URL`); в стиле OpenAI `http://127.0.0.1:8794/coding/v1` |
| Mistral AI | OpenCode, Continue, Aider | `mistral` (8795) | В стиле OpenAI `http://127.0.0.1:8795/v1` |
| xAI (Grok) | OpenCode, Continue (Grok) | `xai` (8796) | В стиле OpenAI `http://127.0.0.1:8796/v1` |
| MiniMax | OpenCode, OpenAI-совместимые клиенты, Claude Code | `minimax` (8797) | В стиле OpenAI `http://127.0.0.1:8797/v1`; Claude Code `ANTHROPIC_BASE_URL=http://127.0.0.1:8797/anthropic` |
| Alibaba (Qwen Coding Plan, свой ключ) | Qwen Code, Claude Code | `qwen-coding` (8798) | В стиле OpenAI `http://127.0.0.1:8798/v1`; в стиле Anthropic `http://127.0.0.1:8798/apps/anthropic` |

В стартовых записях указаны глобальные хосты. У ряда провайдеров есть и региональные хосты (Китай, ЕС, США): подставьте такой хост в `upstream` записи сами, по документации вендора. Ключ должен соответствовать хосту: ключ Qwen Coding Plan работает только на своём хосте, ключ Kimi Code только на `api.kimi.ai`, а Z.ai Coding Plan использует на том же хосте другие пути (`/api/coding/paas/v4`). Aider, Cline, Continue и OpenCode своей записи не имеют: укажите их провайдеру запись этого провайдера (`OPENAI_API_BASE` и `ANTHROPIC_API_BASE` у Aider, поле базового URL в остальных). Ограничения: Codex со входом через ChatGPT ходит в бэкенд ChatGPT, а не на хост API (`chatgpt_base_url` в `~/.codex/config.toml` меняет только поток входа), а Gemini CLI использует `GOOGLE_GEMINI_BASE_URL` только при входе по `GEMINI_API_KEY`: при входе через Google или в Vertex AI прокси трафик не видит. Хосты и пути взяты из документации вендоров (декабрь 2026) и не проверялись на живых аккаунтах; если запрос даёт 404 или 401, сверьте их.

```bash
# terminal 1: OpenAI upstream (same ports as in the starter config)
ailter -name openai
# terminal 2: Anthropic upstream (a second instance)
ailter -name anthropic

# terminal 3: run the agent through the proxy
OPENAI_BASE_URL=http://127.0.0.1:8787/v1 codex
ANTHROPIC_BASE_URL=http://127.0.0.1:8788 claude
```

Сначала проверьте новую конфигурацию с `AILTER_MODE=dry_run`, затем посмотрите лог или файл аудита. Агенты, которые отправляют запросы через собственное облако (например, IDE-ассистенты с бэкендом вендора), таким способом отфильтровать нельзя: прокси видит только тот трафик, который идёт через него.

#### Claude Code с подпиской Claude

Claude Code CLI сохраняет вход через аккаунт Claude (Pro, Max), если задан только `ANTHROPIC_BASE_URL`: запросы идут через прокси, лимиты и оплата подписки остаются. AIlter передаёт заголовки `Authorization` и `anthropic-beta` без изменений, этого достаточно для входа по подписке. Не задавайте для этого `ANTHROPIC_API_KEY` или `ANTHROPIC_AUTH_TOKEN`: любой из них заменяет подписку на оплату по токенам.

Linux, macOS, WSL:

```bash
ANTHROPIC_BASE_URL=http://127.0.0.1:8788 claude
```

Windows (PowerShell):

```powershell
$env:ANTHROPIC_BASE_URL = "http://127.0.0.1:8788"; claude
```

Чтобы настройка сохранилась, добавьте её в `env` файла `~/.claude/settings.json` (`%USERPROFILE%\.claude\settings.json` в Windows):

```json
{
  "env": {
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:8788"
  }
}
```

Проверка маршрута: счётчики `anthropic` в `/_ailter/status` (или в значке в трее) растут с каждым запросом. Через прокси Remote Control отключается. Некоторые проверки по-прежнему идут прямо на `api.anthropic.com`: проверка fast mode и проверка доменов WebFetch (последнюю отключает `skipWebFetchPreflight`); `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` убирает остальной фоновый трафик.

Desktop-приложение Claude так не работает. Его вкладка Chat обращается к облаку Anthropic, и прокси этот трафик не видит. Вкладка Code игнорирует `ANTHROPIC_BASE_URL` из `settings.json` и из окружения; шлюз там задаётся через Developer, Configure Third-Party Inference (после Help, Troubleshooting, Enable Developer Mode), эта настройка требует ключ API или токен шлюза вместо подписки и с AIlter не проверялась.

#### Claude Code с Z.ai GLM

Claude Code работает с моделями GLM через Anthropic-совместимый API Z.ai. При работе через AIlter в `ANTHROPIC_BASE_URL` меняется только хост: `https://api.z.ai/api/anthropic` превращается в `http://127.0.0.1:8791/api/anthropic` (конфиг `zai` стартового файла, upstream `https://api.z.ai`). Ключ Z.ai остаётся в Claude Code и проходит без изменений. При подписке GLM Coding Plan используйте API key из раздела "GLM Coding Plan" профиля Z.ai, а не из другого раздела с API key.

Отдельный каталог настроек отделяет эту конфигурацию от обычного входа Claude Code. Пример `~/.claude-glm/settings.json`:

```json
{
  "env": {
    "ANTHROPIC_AUTH_TOKEN": "<your Z.ai API key>",
    "ANTHROPIC_BASE_URL": "http://127.0.0.1:8791/api/anthropic",
    "ANTHROPIC_DEFAULT_HAIKU_MODEL": "glm-5.3-flash[1m]",
    "ANTHROPIC_DEFAULT_SONNET_MODEL": "glm-5.3[1m]",
    "ANTHROPIC_DEFAULT_OPUS_MODEL": "glm-5.4[1m]",
    "API_TIMEOUT_MS": "3000000"
  },
  "model": "sonnet"
}
```

Запуск с этим каталогом:

```bash
CLAUDE_CONFIG_DIR=$HOME/.claude-glm claude
```

Названия моделей зависят от тарифа Z.ai, берите их из документации Z.ai. Проверка маршрута: счётчики `zai` в `/_ailter/status` (или в значке в трее) растут с каждым запросом. Если AIlter не запущен, Claude Code выдаёт ошибку соединения; чтобы снова работать напрямую, верните `ANTHROPIC_BASE_URL` к `https://api.z.ai/api/anthropic`.

#### ZCode с Z.ai GLM

ZCode (клиент Z.ai для программирования) ходит через прокси только через собственный провайдер с API-ключом. Встроенные провайдеры Z.ai (Z.ai Coding Plan, вход через аккаунт Z.ai) используют свой адрес и идут мимо AIlter. Проверено в Windows, AIlter запущен на той же машине.

1. Добавьте свой провайдер: имя, например `AIlter`; формат API Anthropic Messages; Base URL `http://127.0.0.1:8791/api/anthropic`; API key: ваш ключ Z.ai. При подписке GLM Coding Plan берите ключ из раздела "GLM Coding Plan" профиля Z.ai: в профиле два раздела с API key, и ключ из другого раздела с Coding Plan не работает.
2. Добавьте в него модель: Model ID `glm-5.3` (без суффикса `[1m]`, он нужен только Claude Code). В Input types оставьте Text, Native web search не включайте: этот поиск идёт мимо прокси.
3. Выберите модель в меню моделей и отправьте короткий запрос.

ZCode сохраняет провайдер в своём `provider_config.json`, запись выглядит так:

```json
{
  "providerId": "new-provider",
  "providerName": "AIlter",
  "config": {
    "group": "standard-personal",
    "access": {"type": "api-key", "apiKey": "<your Z.ai API key>"},
    "api": {"type": "anthropic-messages", "baseUrl": "http://127.0.0.1:8791/api/anthropic"},
    "personalModelIds": ["glm-5.3"],
    "modelOrder": ["glm-5.3"]
  }
}
```

Проверка маршрута: счётчики `zai` в `/_ailter/status` (или в значке в трее) растут с каждым запросом. 404 означает неверный Model ID или Base URL, 401 означает, что ключ не подходит к пути. Если ZCode работает в Windows, а AIlter в WSL, Windows видит порт WSL только при пробросе localhost (`localhostForwarding=true` или `networkingMode=mirrored` в секции `[wsl2]` файла `%USERPROFILE%\.wslconfig`); проверьте командой `curl.exe -s http://127.0.0.1:8786/_ailter/health` в PowerShell.

### Работа в фоне

`ailter serve -config <файл>` работает в любой ОС. Встроенные команды службы есть только в Windows. В Linux и macOS службу может создать скрипт установки (`install.sh`), см. «Скрипт» в разделе «Установка»; иначе небольшой файл службы пишется вручную, как показано ниже. Одна служба обслуживает все конфигурации файла (по порту на каждую), поэтому для нескольких upstream нужны один файл и одна служба, см. «Несколько конфигураций в одном файле».

#### Windows

```
ailter install [-config f] [-log f] [-now] [-status-port N] [-replace-config]   # register a Task Scheduler task "ailter" (and "ailter-tray" when the icon program is present)
ailter install -tray-only [-now]             # register only the tray icon task
ailter status [-config f]                    # installed / running / health check
ailter uninstall                             # stop and remove the tasks
```

`install` не требует прав администратора: он создаёт задачу для текущего пользователя, которая запускает `ailter serve` при **входе в систему** (а не при загрузке), перезапускает его после сбоя и не имеет ограничения по времени. Используйте `-now`, чтобы запустить сразу. Запускайте команду из окончательного расположения `ailter.exe`; если файл позже переместить, нужно снова выполнить `install`.

- Конфиг: `%APPDATA%\ailter\config.jsonc`; создаётся только если отсутствует (стартовый конфиг: запись на каждого провайдера, см. «Стартовый конфиг»; блок `log` - закомментированный пример, поэтому `log.path` нет, пока вы его не раскомментируете), никогда не перезаписывается. Записи правьте там. `install` выводит замечание, что лог фоновой задачи теряется, пока не задан `log.path` (Планировщик заданий не сохраняет stderr).
- Лог: по умолчанию нет. В стартовом конфиге есть закомментированная строка `// "log": {"path": ...}` с `%LOCALAPPDATA%\ailter\ailter.log` (`-log` меняет путь в этом примере); раскомментируйте её, чтобы получить файл. Ротация по размеру: 10 МБ, хранится 3 старых файла (`ailter.log.1` ... `.3`); см. `log.max_mb` и `log.keep`.
- После этого направьте агентов на `http://127.0.0.1:8787` (плюс обычный путь), см. таблицу выше. `status` показывает, существует ли задача и запущена ли она, и опрашивает `/_ailter/health`; при включённом порте статуса ещё печатает "Config loaded HH:MM:SS" и последнюю отклонённую перезагрузку ("Last error: ...").
- В других системах эти команды выводят «install is only supported on Windows».

#### Linux (systemd)

Пользовательская служба systemd запускает `ailter` при входе и перезапускает после сбоя. Сначала создайте конфиг (`~/.config/ailter/config.jsonc`, с `upstream` и остальным), затем создайте `~/.config/systemd/user/ailter.service`:

```ini
[Unit]
Description=ailter filtering proxy
After=network-online.target

[Service]
ExecStart=%h/.local/bin/ailter serve -config %h/.config/ailter/config.jsonc
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
```

`%h` - ваш домашний каталог. systemd нужен абсолютный путь к бинарнику. Если `ailter` лежит в другом месте (например, `~/go/bin/ailter` после `go install`), измените `ExecStart`.

```bash
systemctl --user daemon-reload
systemctl --user enable --now ailter      # запустить сейчас и при каждом входе
systemctl --user status ailter
journalctl --user -u ailter -f            # следить за логом
systemctl --user restart ailter           # после обновления или смены конфига, которую `ailter reload` не применяет
```

Служба стартует при входе. Чтобы она стартовала при загрузке без входа, один раз выполните `loginctl enable-linger "$USER"`.

> Подсказка: `loginctl enable-linger "$USER"` запускает службу при загрузке системы, до входа в сеанс. Выполните один раз; права root не нужны.

`Restart=on-failure` перезапускает службу после сбоя, но не после штатного выхода, поэтому после `ailter stop` (см. "Остановка") служба остаётся остановленной до следующего `systemctl --user start ailter`.

Без `log.path` лог идёт в stderr, который собирает journald. Если задан `log.path` (например, `~/.local/state/ailter/ailter.log`), лог пишется в этот файл.

#### macOS (launchd)

Пользовательский агент launchd запускает `ailter` при входе и перезапускает его после сбоя. Штатный выход (`ailter stop`) оставляет его остановленным; `launchctl kickstart` или следующий вход запускают его снова. Сначала создайте конфиг (`~/.config/ailter/config.jsonc`), затем создайте `~/Library/LaunchAgents/io.github.dv-proj.ailter.plist`. launchd не раскрывает `~` и `$HOME`: везде замените `/Users/YOU` на свой настоящий домашний путь.

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>io.github.dv-proj.ailter</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Users/YOU/.local/bin/ailter</string>
    <string>serve</string>
    <string>-config</string>
    <string>/Users/YOU/.config/ailter/config.jsonc</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <dict>
    <key>SuccessfulExit</key>
    <false/>
  </dict>
  <key>StandardOutPath</key>
  <string>/Users/YOU/Library/Logs/ailter.log</string>
  <key>StandardErrorPath</key>
  <string>/Users/YOU/Library/Logs/ailter.log</string>
</dict>
</plist>
```

Если бинарник лежит в другом месте (например, `/Users/YOU/go/bin/ailter`), измените первую строку в `ProgramArguments`.

```bash
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/io.github.dv-proj.ailter.plist   # load and start
launchctl print gui/$(id -u)/io.github.dv-proj.ailter                                    # state
launchctl kickstart -k gui/$(id -u)/io.github.dv-proj.ailter                             # restart after a config change
launchctl bootout gui/$(id -u)/io.github.dv-proj.ailter                                  # stop and unload
```

Агент стартует при входе. Лог - `~/Library/Logs/ailter.log`. Если в конфиге задан `log.path`, лог идёт туда, а файлы из plist ловят только вывод при сбоях.

#### Любая ОС без менеджера служб

Запустите в фоне из оболочки и задайте `log.path`, потому что stderr никто не собирает:

```bash
nohup ailter serve -config ~/.config/ailter/config.jsonc >/dev/null 2>&1 &
```

Чтобы запускать при входе, добавьте эту строку в профиль оболочки (`~/.profile` или `~/.zshrc`). Не запускайте вторую копию: пока служба работает, `serve` с теми же портами не сможет их занять (а при заданном `status_listen` откажется стартовать, потому что порт статуса отвечает). Несколько upstream кладите в один конфиг-файл, один процесс обслуживает их все.

### Применение изменений конфига

Есть два способа: перечитать конфиг в работающем процессе (без перезапуска, нужен порт статуса) или перезапустить его. В обоих случаях сначала проверьте файл, тогда сломанный конфиг не дойдёт до службы:

```
ailter serve -check -config <файл>
```

#### Перезагрузка без перезапуска

```
ailter reload [-config f] [-status addr]
```

`reload` просит работающий AIlter через его порт статуса (см. "Порт статуса и значок в трее") заново прочитать конфиг-файл. Адрес берётся из `-status` (`host:port` или URL) или, без него, из `status_listen` конфига, найденного по обычным правилам (`-config`, `AILTER_CONFIG`, пользовательский файл). Если порт статуса выключен, `reload` сообщает об этом и завершается с кодом 2: один раз задайте `status_listen` и перезапустите ailter. Читается тот файл, с которым запущен процесс, с теми же флагами и окружением (`-listen`, `-mode`, `AILTER_MODE` и так далее по-прежнему сильнее файла).

Что применяет перезагрузка, для каждой работающей конфигурации: `allow`, `exclude`, `modules`, `custom`, `json`, `mode`, `restore`, `placeholder`, `max_body_mb`, `scan_timeout_ms` и `cache_mb`. Движок пересобирается и подменяется за один шаг: запросы в работе заканчиваются по старым правилам, следующий запрос идёт по новым, счётчики порта статуса продолжают считать. Файлы аудита и лога остаются открытыми.

Что требует перезапуска: `listen`, `upstream`, `log`, `audit`, `status_listen`, `status_shutdown` и набор конфигураций (добавленная в файл или удалённая из него конфигурация). Перезагрузка их не трогает и выводит по конфигурациям с именами полей (например `zai: listen, log.level`); работающий прокси продолжает работать со старыми значениями. Применяется только движковая часть той же конфигурации.

Если новый файл неверен, ничего не меняется: остаются старые правила, `reload` печатает ошибку (с именем поля) и завершается с кодом 2. Коды выхода: 0 применено (в том числе когда для части настроек нужен перезапуск), 2 неверный конфиг или порт статуса выключен, 1 AIlter не отвечает. В трее есть то же действие, см. "Значок в трее".

За этим стоит `POST /_ailter/reload` на порту статуса. Он принимает только `Content-Type: application/json` и отклоняет любой запрос с заголовком `Origin` (веб-страница не может вызвать перезагрузку):

```bash
curl -X POST -H 'Content-Type: application/json' http://127.0.0.1:8786/_ailter/reload
# {"applied":["zai"],"restart_needed":[{"config":"zai","fields":["listen"]}]}
```

#### Остановка

```
ailter stop [-config f] [-status addr]
```

`stop` просит работающий AIlter через его порт статуса завершиться: он доделывает запросы в работе и выходит с кодом 0. Адрес находится так же, как для `reload`. Коды выхода: 0 принято (AIlter останавливается), 2 отказ (`status_shutdown` равен `false`), порт статуса выключен или неверный локальный конфиг, 1 AIlter не отвечает. За этим стоит `POST /_ailter/shutdown` с теми же защитами, что у перезагрузки (`Content-Type: application/json`, нет заголовка `Origin`); ответ `202 {"status":"stopping"}` или `403 {"error": ...}`, когда `status_shutdown` равен `false`.

`status_shutdown` - настройка конфига, по умолчанию `true`, общая для всех конфигураций процесса, как `status_listen`; изменение требует перезапуска. Значение `false` запрещает остановку через порт статуса (`GET /_ailter/status` тогда сообщает `"shutdown_allowed": false`).

Менеджеры служб: Планировщик заданий Windows (перезапуск только при сбое), systemd (`Restart=on-failure`) и plist launchd из этого руководства (`SuccessfulExit` равен false) считают код выхода 0 осознанной остановкой и AIlter не перезапускают. Служба стартует снова при следующем входе или по команде запуска.

#### Перезапуск

Перезапуск применяет всё и затрагивает все конфигурации файла (это один процесс).

1. Перезапустите:

   | Где запущено | Перезапуск |
   |---|---|
   | Windows, Планировщик заданий | `schtasks /End /TN ailter`, затем `schtasks /Run /TN ailter` |
   | Linux, systemd | `systemctl --user restart ailter` (после правки `ailter.service` сначала выполните `systemctl --user daemon-reload`) |
   | macOS, launchd | `launchctl kickstart -k gui/$(id -u)/io.github.dv-proj.ailter` |
   | Любая ОС, запуск вручную или через `nohup` | остановите процесс (Ctrl+C или `pkill -x ailter`) и запустите снова |

   В Windows не используйте `ailter install -now` для перезапуска: он заново регистрирует задачу, но не останавливает работающий экземпляр.

2. Убедитесь, что служба работает: `ailter status` (Windows), `systemctl --user status ailter` (Linux), `curl http://127.0.0.1:8787/_ailter/health` (любая ОС, подставьте свой `listen`). `ailter serve -explain` показывает, откуда взято каждое значение.

Необязательно в Linux: добавьте `ExecStartPre=%h/.local/bin/ailter serve -check -config %h/.config/ailter/config.jsonc` в секцию `[Service]`, тогда systemd не запустит службу с неверным конфигом.

### Команды и проверка работоспособности

```
ailter [serve] [-config f] [-listen addr] [-upstream url] [-mode enforce|dry_run] [-log-level l] [-name n] [-status-listen addr|off] [-check] [-explain]
ailter scan [-config f] [-name n] [-json] [-show] [file]     # redacted text to stdout, findings table to stderr
ailter check-config [-config f] [-name n]                    # validate; print the effective config with defaults
ailter init [-config f] [-log f] [-status-port N] [-replace-config]   # create the starter config if it is missing
ailter install [-config f] [-log f] [-now] [-tray-only] [-status-port N] [-replace-config]   # Windows: run at logon via Task Scheduler
ailter uninstall                                             # Windows: remove the logon tasks
ailter status [-config f]                                    # Windows: installed / running / health check
ailter reload [-config f] [-status addr]                     # apply the config file to the running ailter (needs the status port)
ailter stop [-config f] [-status addr]                       # stop the running ailter (needs the status port; see status_shutdown)
ailter version                                               # the version (also -version)
ailter help                                                  # all commands (also -h, --help)
```

- `scan` читает файл, указанный после флагов, или stdin, если файла нет или он равен `-` (поэтому `ailter scan notes.md` работает и в Windows PowerShell, где `<` недоступен). Выводит `entity  label  line:col  len  action` для каждой находки. `-show` добавляет исходное значение (вывод только для локального использования, для настройки). `-json` обрабатывает вход как тело запроса.
- Коды возврата: 0 - успех, 1 - ошибка выполнения (в том числе занятый порт и `install`/`uninstall`/`status` в не-Windows системе), 2 - ошибка конфигурации или флагов, 3 (только `scan`) - что-то было бы заблокировано.
- Без подкоманды программа запускает `serve`.
- `-check` проверяет конфиг вместе с флагами и переменными окружения так же, как `serve` при старте (включая регулярные выражения и блок `network`), печатает `config ok` и завершается с кодом 0, либо с кодом 2 и именем поля. Порт не открывается, файлы лога и аудита не создаются. Используйте перед перезапуском или как `ExecStartPre` в службе.
- `GET /_ailter/health` на порту прокси возвращает `200 {"status":"ok"}` и никогда не пересылается дальше. Отдельный порт статуса (следующий раздел) имеет тот же путь.

### Порт статуса и значок в трее

Каждый процесс `ailter serve`, запущенный от конфиг-файла (все конфигурации файла вместе) может открыть ещё один небольшой **порт статуса**. В самой программе он **выключен** по умолчанию; установщики спрашивают о нём отдельно от значка в трее и предлагают `127.0.0.1:8786` (по умолчанию Yes). Он отвечает на два GET-пути, на POST-пути `/_ailter/reload` и `/_ailter/shutdown` и больше ни на что:

| Путь | Ответ |
|---|---|
| `/_ailter/health` | `200 {"status":"ok"}` |
| `/_ailter/status` | JSON: `version`, `pid`, `host` (имя машины, пусто, если неизвестно), `started`, `uptime_s`, `shutdown_allowed`, `config_loaded_at` (когда конфиг последний раз успешно загружен: старт или последняя удачная перезагрузка), `last_error` (текст последней отклонённой перезагрузки, отсутствует, если последняя загрузка прошла) и для каждой конфигурации `name`, `listen`, `upstream` (пароль в URL показан как `***`), `mode`, `requests`, `redacted`, `blocked`, `errors`, `last_request` |
| `POST /_ailter/reload` | заново читает конфиг-файл, см. "Применение изменений конфига": JSON `applied` (имена конфигураций) и `restart_needed` (`config`, `fields`); `400 {"error": ...}`, когда новый конфиг неверен |
| `POST /_ailter/shutdown` | останавливает AIlter, см. "Остановка": `202 {"status":"stopping"}` или `403 {"error": ...}`, когда `status_shutdown` равен `false` |

```bash
curl http://127.0.0.1:8786/_ailter/status
```

Счётчики обнуляются при старте процесса. `requests` считает просканированные запросы с телом, `redacted` - заменённые значения, `blocked` - запросы, отклонённые действием `block` (403), `errors` - запросы, которые завершились ошибкой при сканировании или при обращении к upstream. Содержимое запросов никогда не сохраняется и не показывается.

Заголовок и подсказка трея называют машину ("AIlter 1.0 on myhost: running"), потому что `ailter-tray -status` может следить за AIlter на другой машине. Сам `status_listen` остаётся только loopback, поэтому для этого нужен туннель или проброс порта (например `ssh -L 8786:127.0.0.1:8786 host` или localhost forwarding в WSL).

Настройка: `status_listen` в конфиге (также `-status-listen`, `AILTER_STATUS_LISTEN`), по умолчанию выключен. Это должен быть loopback-адрес (`127.0.0.1`, `::1` или `localhost`) с портом, отличный от каждого `listen`. `"off"` явно выключает его (удобно в `_default`). Порт общий для всех конфигураций процесса, поэтому задавайте его один раз, лучше в `_default`; разные значения в двух конфигурациях - ошибка конфигурации. Без `status_listen` порта статуса нет. `status_shutdown` (по умолчанию `true`) решает, может ли `POST /_ailter/shutdown` и `ailter stop` остановить процесс; правило общности то же, флага и переменной окружения нет. Ожидается один `ailter` на пользователя: если на порту статуса уже отвечает другой AIlter, `serve` завершается с кодом 1 и сообщением. Если порт занят чужой программой, прокси всё равно запускается и пишет предупреждение.

Чтобы включить монитор вручную, добавьте строку в конфиг (затем перезапустите AIlter):

```json
{
  "_default": { "status_listen": "127.0.0.1:8786" }
}
```

#### Значок в трее

`ailter-tray` - отдельная небольшая программа, которая показывает значок в области уведомлений (Windows) или в системном трее (рабочие столы Linux) и опрашивает порт статуса каждые 5 секунд:

- значок зелёный, когда AIlter работает, серый, когда он не отвечает, янтарный, когда какая-либо конфигурация в `dry_run`;
- подсказка - сводка в одну строку ("AIlter: 2 upstreams, 41 redacted");
- меню перечисляет все конфигурации (`name  listen -> upstream host  N req, M redacted`, blocked и errors только если не ноль), затем строка "Config loaded HH:MM:SS" (местное время, с датой, если это не сегодня; по ней видно, что "Reload config" сработал) и, только после отклонённой перезагрузки, "Last error: ..." (одна строка, полный текст в подсказке), затем "Open log", "Open config", "Reload config" (когда прокси работает), "Stop AIlter" (когда прокси работает и `status_shutdown` это разрешает), "Launch AIlter" (когда прокси остановлен) и "Quit tray". "Reload config" делает то же, что `ailter reload`, и показывает результат в первой строке и в подсказке 15 секунд ("reloaded", "reloaded, restart needed: zai: listen", "reload failed: ..."). "Stop AIlter" делает то же, что `ailter stop` ("stop requested", "stop is disabled in the config (status_shutdown)", "stop failed: ..."); подтверждения нет. "Launch AIlter" запускает фоновую службу, если она есть (`systemctl --user start ailter` в Linux, `schtasks /Run /TN ailter` в Windows, `launchctl kickstart gui/<uid>/io.github.dv-proj.ailter` в macOS), а если команда службы не сработала, сам запускает `ailter serve` отдельным процессом и без окна консоли; если не вышло ни то ни другое, первая строка говорит "launch failed: ...". Пункт скрыт, когда `status_listen` выключен: трей не может узнать, работает ли AIlter. Выход из трея никогда не останавливает прокси.

Флаги: `-status` (URL или `host:port`, окружение `AILTER_STATUS_ADDR`; без него адрес берётся из `status_listen` конфига, а `http://127.0.0.1:8786` используется только когда конфиг неизвестен), `-interval` (по умолчанию `5s`), `-config`, `-log` (файл лога, который нужно открыть; иначе берётся из конфига), `-ailter` (путь к `ailter`, по умолчанию рядом с треем), `-start` (сделать то же, что "Launch AIlter", если никто не отвечает), `-debug-log` (файл для диагностики: у трея нет stderr), `-version`.

Если конфиг есть, а `status_listen` выключен, трей не опрашивает порт: заголовок "AIlter: status port is off (set status_listen in the config)", значок серый, "Open config" работает.

WSL2: трей в Windows может остановить `ailter`, запущенный в WSL2, если проброс localhost делает его порт статуса доступным из Windows (см. заметку про ZCode выше); "Launch AIlter" всегда запускает копию для Windows. Эту связку со стороны трея не проверяли.

Где он находится: `ailter-tray` входит в zip и установщики для Windows и в `tar.gz` для Linux. Сборки для macOS пока нет (для строки меню нужен нативный набор инструментов). Для Linux нужен рабочий стол, который показывает значки в трее (StatusNotifier: KDE, GNOME с расширением AppIndicator, XFCE и так далее). На сервере, без `DISPLAY` или `WAYLAND_DISPLAY`, и в WSL трей печатает "no graphical session, nothing to do" и завершается с кодом 0, поэтому его безопасно добавлять в любой автозапуск.

Как он устанавливается:

- **Вопрос про порт статуса:** он отделён от значка в трее: порт статуса нужен трею, но также `ailter reload` и `ailter stop`, поэтому установщики спрашивают о нём всякий раз, когда записывают стартовый конфиг (конфига нет или он заменяется по запросу), с треем или без, в том числе в WSL и при простой установке (без службы и без трея). Ответ по умолчанию: Yes. Скрипты спрашивают `Switch the status port on (127.0.0.1:8786; used by the tray icon, "ailter reload" and "ailter stop")? [Y/n]`, а после Yes `Status port [8786]:` (Enter означает 8786). `AILTER_STATUS=1` отвечает Yes заранее (порт 8786 или `AILTER_STATUS_PORT`), `AILTER_STATUS=0` не спрашивает и оставляет порт выключенным, `AILTER_STATUS_PORT=N` подразумевает Yes и отвечает на вопрос о порте. Без терминала и без этих переменных ответ Yes с портом 8786, и об этом печатается заметка. В установщике Windows есть задача "statusport" (включена по умолчанию, не зависит от задач трея и входа); страница мастера "Status port" (по умолчанию 8786) показывается, когда она отмечена. Тихая установка принимает `/STATUSPORT=N`, а при `/TASKS=` задачу нужно перечислить (`/TASKS=statusport,...`), иначе порт останется выключенным. Если не отмечены ни задача входа, ни трей, установщик всё равно создаёт конфиг (`ailter init`), и `install.ps1` делает то же при простой установке. Новый конфиг получает `status_listen`; существующий конфиг никогда не правится, вместо этого печатается заметка с точной строкой.
- **Windows:** в установщике есть флажок "Show the AIlter icon in the notification area at logon". Скрипт PowerShell задаёт тот же вопрос (`AILTER_TRAY=1` или `0` отвечает заранее; он задаётся только если вы не выбрали запуск AIlter при входе, потому что этот выбор регистрирует и значок). `ailter install` регистрирует вторую задачу при входе `ailter-tray`, если `ailter-tray.exe` лежит рядом с `ailter.exe`; `ailter install -tray-only` регистрирует только значок. `ailter install ... -status-port N` создаёт отсутствующий конфиг с `"status_listen":"127.0.0.1:N"` (также с `-tray-only`); существующий конфиг не правится, команда печатает строку, которую нужно добавить. `ailter uninstall` удаляет обе задачи, `ailter status` показывает обе. Задача трея не запускает прокси: его запускает задача `ailter`. Меню "Пуск": в установщике есть включённая по умолчанию задача "Add the AIlter tray icon to the Start menu" (тихая установка: `/TASKS=startmenu`; при `/TASKS` выполняются только перечисленные задачи), `install.ps1` создаёт такой же ярлык `AIlter`, если не задано `AILTER_START_MENU=0`. Он запускает `ailter-tray.exe` без аргументов, поэтому трей берёт конфиг из пути по умолчанию или из `AILTER_CONFIG`; ярлык создаётся для текущего пользователя, при удалении он убирается.
- **Linux:** `install.sh` кладёт `ailter-tray` рядом с `ailter`. В графическом сеансе (не WSL) он спрашивает "Show the AIlter icon in the system tray (starts at login)? [y/N]" (`AILTER_TRAY=1` или `0` отвечает заранее) и записывает `~/.config/autostart/ailter-tray.desktop`. `uninstall.sh` удаляет файл и останавливает трей.
- **Вручную:** запустите `ailter-tray` (добавьте `-start`, если он должен также запускать `ailter serve` без окна консоли). Чтобы запускать его при входе, добавьте его в автозапуск рабочего стола.

### Устранение неполадок

- Проверить, что работает: откройте `http://127.0.0.1:8787/_ailter/health` (ваш `listen`) или, если включён `status_listen`, `http://127.0.0.1:8786/_ailter/health` (или выполните `curl`). Должен прийти ответ `200 {"status":"ok"}`. В Windows то же делает `ailter status`.
- Порт занят: другой процесс (часто второй `ailter`) держит `127.0.0.1:8787`. Остановите его или задайте другой `listen` (`-listen`).
- Код возврата 2 при старте: ошибка конфигурации. В сообщении указано поле (неизвестное поле или недопустимое значение). Выполните `ailter serve -check -config <файл>` (проверяет все конфигурации файла).
- `403` с `ailter_blocked`: сработал модуль с действием `block`. В сообщении указаны сущность и JSON-путь, но не значение. Используйте `AILTER_MODE=dry_run`, чтобы увидеть находки, или измените действие модуля или список `allow`.
- `502` на каждый запрос при заданном `network.bind`: интерфейс отсутствует или опущен. Так и должен работать kill switch. Поднимите интерфейс или уберите `bind`.
- Где лог: Windows - файл `log.path` (раскомментируйте пример `log` в стартовом конфиге; без него у фоновой задачи лога нет). Linux с systemd - `journalctl --user -u ailter` или файл `log.path`. macOS - `~/Library/Logs/ailter.log` или файл `log.path`. В терминале - stderr.
- Изменения в конфиге не действуют: файл читается при старте. Выполните `ailter reload` (нужен порт статуса; он перечислит настройки, которым всё ещё нужен перезапуск) или перезапустите процесс или службу.

## Конфигурация

### Основы

Приоритет: флаг > переменная окружения > конфиг-файл > встроенные значения по умолчанию. Файл берётся из `-config`, затем из `AILTER_CONFIG`, затем это пользовательский файл, если он существует: `%APPDATA%\ailter\config.jsonc` в Windows, `~/.config/ailter/config.jsonc` в Linux и macOS (`$XDG_CONFIG_HOME/ailter/config.jsonc`, если задана). Те же файлы используют установщики, `ailter install`, `ailter status` и трей. Без файла действуют значения по умолчанию, а порт статуса выключен; пользовательский файл создаёт только голый `ailter` (см. «Стартовый конфиг»). Неизвестные поля и любое недопустимое значение останавливают процесс с кодом 2 и сообщением с именем поля.

Файл - JSON-объект, ключи которого являются именами конфигураций, а значения содержат поля конфигурации (примеры ниже). Зарезервированный ключ `_default` хранит значения, общие для всех, см. «Несколько конфигураций в одном файле». Поля ниже относятся к одной конфигурации.

Пользовательский файл называется `config.jsonc` (JSON с комментариями, см. ниже). В `-config` и `AILTER_CONFIG` подходит любое имя файла.

В файле допустимы комментарии `//` и `/* */`; загрузчик убирает их перед разбором. Завершающие запятые перед `}` или `]` допустимы (в том числе с комментариями между ними), номера строк в сообщениях об ошибках остаются верными.

| Флаг | Env | Поле конфига |
|---|---|---|
| `-config` | `AILTER_CONFIG` | - |
| `-listen` | `AILTER_LISTEN` | `listen` |
| `-upstream` | `AILTER_UPSTREAM` | `upstream` |
| `-mode` | `AILTER_MODE` | `mode` |
| `-log-level` | `AILTER_LOG_LEVEL` | `log.level` |
| `-status-listen` | `AILTER_STATUS_LISTEN` | `status_listen` (общий для всех конфигураций процесса; по умолчанию выключен) |

### Стартовый конфиг

Установщики создают пользовательский конфиг (путь см. в «Основах»), если его нет, и никогда его не перезаписывают; `ailter init [-config f] [-log f] [-status-port N]` делает то же вручную на любой ОС. Голый `ailter` или `ailter serve` (без флагов и аргументов) тоже создаёт отсутствующий пользовательский конфиг, без `log.path` и с выключенным портом статуса, печатает в stderr одну строку с путём и запускает его; если файл создать нельзя, печатает предупреждение и продолжает без файла. С любым флагом, с `-config` или при заданном `AILTER_CONFIG` файл не создаётся. В новом файле одна конфигурация на провайдера и, если вы выбрали порт статуса, `status_listen` в `_default`. Блок `log` всегда закомментирован: `// "log": {"path": ...}`, путь - значение `-log`, иначе `ailter.log` в каталоге логов по умолчанию (`-log` задаёт и каталог закомментированного примера `audit`). Пока вы его не раскомментируете, `log.path` нет: служба пишет лог в stderr (journald в Linux), а фоновая задача Windows лог теряет. `install.sh` и `ailter install` выводят об этом замечание.

Файл - JSON с комментариями. Он начинается с поясняющего комментария. В `_default` также лежат закомментированные примеры `log`, `allow`, `exclude`, `custom`, `audit` (`path`, `detail`, `"fingerprint": false`, `"replacements": false`), `max_body_mb` и `network`, а также живой блок `"modules": {` ... `},`, затем настоящий ключ `"mode": "enforce"`; живая строка только `"email"` и `"token"` (`"action": "redact"`), остальные сущности закомментированы и выключены, пока вы их не раскомментируете. Примеры `modules` и `exclude` строятся из каталога модулей, поэтому в них перечислены все сущности (с рекомендуемым действием и параметрами) и все исключения; новый модуль появляется там сам. Чтобы включить пример, уберите `// ` перед его строками; скобки `modules` уже включены, раскомментируйте только нужные строки сущностей (у последней запятая может остаться). У каждой конфигурации провайдера есть строка-комментарий `Clients: ...` с агентами, которые её используют.

Чтобы получить стартовый конфиг при уже существующем, замените его: `ailter init -replace-config` (и `ailter install -replace-config` в Windows) переименовывает старый файл в `config.ГГГГММДД-ЧЧММСС.jsonc` (дата и время замены; если имя занято, перед `.jsonc` добавляется `-N`) и пишет новый; ничего не удаляется. По умолчанию старый конфиг сохраняется на месте. `install.sh` и `install.ps1` спрашивают об этом, если найден конфиг и впервые настраивается служба или значок в трее (`AILTER_REPLACE_CONFIG=1` отвечает «да», `0` никогда не спрашивает), а в установщике Windows есть невыбранная по умолчанию задача «Replace the existing config with the starter config» (тихо: `/TASKS=replaceconfig`), она показана только если конфиг есть. Дальше идут порты из таблицы. В новом файле по одной конфигурации на каждого провайдера, а в `_default` лежат `log.path` и, если вы выбрали порт статуса, `status_listen`:

| Конфигурация | Listen | Upstream |
|---|---|---|
| `openai` | `127.0.0.1:8787` | `https://api.openai.com` |
| `anthropic` | `127.0.0.1:8788` | `https://api.anthropic.com` |
| `gemini` | `127.0.0.1:8789` | `https://generativelanguage.googleapis.com` |
| `deepseek` | `127.0.0.1:8790` | `https://api.deepseek.com` |
| `zai` | `127.0.0.1:8791` | `https://api.z.ai` |
| `qwen` | `127.0.0.1:8792` | `https://dashscope-intl.aliyuncs.com` |
| `moonshot` | `127.0.0.1:8793` | `https://api.moonshot.ai` |
| `kimi-code` | `127.0.0.1:8794` | `https://api.kimi.ai` |
| `mistral` | `127.0.0.1:8795` | `https://api.mistral.ai` |
| `xai` | `127.0.0.1:8796` | `https://api.x.ai` |
| `minimax` | `127.0.0.1:8797` | `https://api.minimax.io` |
| `qwen-coding` | `127.0.0.1:8798` | `https://coding-intl.dashscope.aliyuncs.com` |

Список берётся из `internal/config/starter_providers.json` (встроен в бинарник; чтобы изменить список, правьте файл и пересоберите). Порты идут от 8787 вверх в порядке этого файла и пропускают порт статуса, поэтому порт статуса внутри этого диапазона сдвигает последующие записи на единицу. `serve` открывает каждую запись, так что ненужные удалите (неиспользуемая запись только занимает порт). `modules`, `mode` и остальное добавляйте в запись или в `_default`, см. «Несколько конфигураций в одном файле». `ailter serve -explain` покажет действующие значения.

### Примеры

Минимальный:

```json
{"default": {"upstream": "https://api.z.ai", "modules": {"token": "block"}}}
```

Типичный:

```json
{
  "default": {
    "listen": "127.0.0.1:8787",
    "upstream": "https://api.z.ai",
    "allow": ["support@mycompany.com", "re:^\\+7 ?800"],
    "exclude": ["uuid", "hex_hash", "semver"],
    "modules": {
      "phone": {"action": "redact", "params": {"min_digits": 7}},
      "token": {"action": "block", "params": {"min_entropy": 3.2}},
      "ip": "off",
      "ru_inn": {"action": "redact", "params": {"require_context": false}}
    },
    "custom": [
      {"name": "client", "label": "CLIENT", "literals": ["Acme Corp", "Ivan Petrov"]},
      {"name": "project", "patterns": ["\\bPRJ-[0-9]{4}\\b"], "action": "block", "priority": 95}
    ],
    "audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true}
  }
}
```

Выполните `ailter check-config -config file.jsonc`, чтобы увидеть все поля, где неуказанные сущности показаны с действием `off`, и их параметры. Справочник по полям, параметрам и значениям по умолчанию - в разделах 4 и 5.1 спецификации ([docs/SPEC.md](SPEC.md)); параметры `module_host` (`hosts`, `except`) и команды `install`, `uninstall`, `status` описаны только в этом руководстве.

Сущность активна, только если она указана в `modules`: `"email": "redact"`, `"token": "block"` или объект (`params`, `label` или `allow` означают `redact`, если `action` не говорит иначе). Неуказанные сущности выключены, а `"name": "off"` выключает указанную. Пустой или отсутствующий `modules` не включает ни одной сущности: ничего не фильтруется, а `-check`, `-explain`, лог запуска и перезагрузка конфига предупреждают `no modules enabled, nothing is filtered: list entities in "modules" (for example "email": "redact") or add custom entities`. Это верно для файлов конфигурации, запусков только с флагами, `scan` и голого первого запуска. Сущности `custom` считаются активными, исключения нет. Стартовый конфиг указывает `email`, а остальные сущности оставляет закомментированными строками.

### Сущности

| Имя | Метка | Приоритет | Что обнаруживает (рекомендуется указать; пока не указана, не включена) |
|---|---|---|---|
| `private_key` | PRIVATE_KEY | 100 | приватные ключи PEM (без строки END: до конца строки) |
| `url_creds` | CREDS | 95 | `user:pass` в `scheme://user:pass@host` |
| `token` | TOKEN | 90 / 10 | известные форматы API-ключей, секреты вида `key=value`, `Bearer`/`Basic`, секретные ключи JSON; общие шаблоны длинных последовательностей с приоритетом 10 |
| custom | upper(name) | 85 | литералы и регулярные выражения из `custom` |
| `email` | EMAIL | 80 | адреса электронной почты |
| `iban` | IBAN | 75 | IBAN с проверкой mod-97 |
| `card` | CARD | 70 | 13-19 цифр с проверкой Luhn |
| `module_host` | HOST | 65 | приватные хосты из `hosts` (домен + поддомены, `*.tld`); ничего не находит, пока не задан `hosts` |
| `ru_passport`, `ru_snils`, `ru_inn` | PASSPORT, SNILS, INN | 60 | российские документы с контрольной суммой и контекстными словами |
| `ip` | IP | 55 | публичные IPv4/IPv6 (частные, loopback и документационные диапазоны сохраняются) |
| `phone` | PHONE | 20 | последовательность из не менее чем `min_digits` (по умолчанию 9) цифр с разделителями (пробел, табуляция, `( ) , / \ _ + -`); точка не разделитель, поэтому `2026-12-15` и `+7 912.345.67.89` по умолчанию не находятся |

Пересечения разрешаются по приоритету; непокрытый остаток проигравшего совпадения сканируется заново. Исключения (`uuid`, `hex_hash` по умолчанию; `iso_date`, `semver` опционально) и списки allow защищают свой фрагмент от детекторов с меньшим приоритетом. Имена, адреса и названия компаний автоматически не обнаруживаются: используйте литералы `custom`.

Действия: `redact` (заменить плейсхолдером вроде `[PHONE_1]`, в ответе восстановить), `block` (отклонить запрос с кодом 403), `off`.

### Скрытие приватных репозиториев и хостов

`module_host` скрывает имена приватных хостов в импортах и манифестах (`go.mod`, `package.json`, `requirements.txt`, `pom.xml`, `.npmrc`, git remotes). Заменяется только хост, путь остаётся, так что модель по-прежнему видит, какие пакеты лежат вместе. Один и тот же хост в пределах запроса всегда получает один и тот же плейсхолдер, а оригинал восстанавливается в ответах (включая аргументы вызовов инструментов), поэтому правки `go.mod` продолжают работать.

```json
{
  "default": {
    "modules": {
      "module_host": {"params": {
        "hosts": ["my-secret-place.xyz", "*.corp"],
        "except": ["pub.corp"]
      }}
    }
  }
}
```

| Запись | Что скрывает |
|---|---|
| `"example.com"` или `"*.example.com"` | `example.com` и все поддомены |
| `"*.xyz"` | все хосты в домене верхнего уровня `.xyz` |
| `except` | хосты (и их поддомены), которые остаются видимыми |

Голое имя без точки отклоняется; для целого домена верхнего уровня пишите `*.tld`. Wildcard-TLD скрывает и публичные хосты в этой зоне, поэтому те, что нужно оставить, перечислите в `except`. Хосты сопоставляются без учёта регистра; другой регистр получает свой плейсхолдер.

```
module gitlab.my-secret-place.xyz/team/app   ->   module [HOST_1]/team/app
GOPRIVATE=*.my-secret-place.xyz              ->   GOPRIVATE=*.[HOST_2]
```

Поддерживаются только ASCII-имена хостов (punycode). Для имён без домена, например просто каталога `my-secret-place`, нужен литерал `custom`.

### Скрытие имён и названий компаний

Имена, адреса и названия компаний автоматически не определяются. Добавьте их в `custom`: `literals` ищут точный текст (пробел в литерале совпадает и с переводом строки, несколькими пробелами и неразрывным пробелом), `patterns` - регулярные выражения (RE2).

```json
{
  "default": {
    "custom": [
      {"name": "company", "label": "COMPANY", "literals": ["Acme Corp", "ООО Ромашка"]},
      {"name": "author", "label": "AUTHOR", "literals": ["Иван Петров"], "patterns": ["Петров(?:а|у|ым|е)?"]}
    ]
  }
}
```

- Это работает для любого текста в теле запроса, в том числе для содержимого файлов `.md` и `.txt`, которые агент прочитал и отправил. Файлы на диске не меняются, а в ответах оригиналы восстанавливаются.
- Литералы по умолчанию не учитывают регистр (`case_sensitive`: `false`), но совпадают только с точной формой слова. Для склонений и других форм добавьте `pattern`, как `Петров(?:а|у|ым|е)?` выше.
- В шаблонах используйте незахватывающую группу `(?:...)`. С захватывающей группой `(...)` заменяется только группа, а не всё совпадение.
- `\b` в RE2 знает только ASCII-буквы, поэтому рядом с кириллицей не работает. Не опирайтесь на него.
- `"action": "block"` отклоняет запрос с таким значением (403), а не заменяет его.
- Проверьте на своём тексте: `ailter scan -config <файл> -show notes.md` (добавьте `-name <имя>`, если в файле несколько конфигураций). Таблица покажет, что будет найдено.

### JSON-запросы

Описания инструментов не сканируются: значения верхнеуровневых ключей `tools`, `functions`, `function_declarations` и `functionDeclarations` уходят провайдеру без изменений, потому что правка схемы (дата в `$schema`, число в описании) приводит к её отклонению; аргументы и результаты вызовов инструментов сканируются как обычно. Строки сканируются по одной по следующим правилам: значения под ключами из `json.skip_keys` (`model`, `role`, `type`, `id`, `tool_use_id`, ...) в структуре запроса и base64/data-URI блобы не затрагиваются (внутри JSON, который приходит строкой, например в содержимом файла, прочитанного агентом, `skip_keys` не действуют, поэтому телефон под `id` там находится); значения под секретными ключами (`password`, `apiKey`, `authorization`, ...) вырезаются целиком, даже если похожи на base64 (имя считается секретным и с уточнением после корня, например `secret_key`, `aws_secret_access_key` или `token_value`; `token_count` и `max_tokens` - нет); base64-блоб, который декодируется в приватный ключ PEM, тоже вырезается; целые числа JSON из 10 и более цифр (ИНН, телефон, карта) тоже сканируются и при замене становятся строками; JSON, встроенный в строки (OpenAI `function.arguments`), разбирается и сканируется. `thinking` и `signature` непрозрачны: отправляются и показываются без изменений, никогда не восстанавливаются.

### Несколько конфигураций в одном файле

Один файл может описывать несколько прокси (например, по одному на каждый upstream). Каждый ключ верхнего уровня - имя конфигурации, а зарезервированный ключ `_default` хранит значения, общие для всех. В каждой конфигурации одни и те же поля (см. «Основы»). В файле нужна хотя бы одна конфигурация кроме `_default`, а имя соответствует `^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`. Пример:

```json
{
  "zai":    {"listen": "127.0.0.1:8787", "modules": {"token": "block"}},
  "openai": {"listen": "127.0.0.1:8788", "upstream": "https://api.openai.com"},
  "_default": {"upstream": "https://api.z.ai", "max_body_mb": 8, "log": {"path": "/home/me/.local/state/ailter/ailter.log"}}
}
```

- Приоритет от меньшего к большему: значения по умолчанию из кода, `_default`, собственные ключи конфигурации, переменные окружения, флаги.
- Объекты сливаются по ключам (`modules.token` из `_default` и `modules.phone` из конфигурации действуют вместе). Скаляры и массивы заменяются целиком. Модуль, записанный строкой, и модуль-объект заменяют друг друга.
- `ailter serve` запускает все конфигурации в одном процессе, по одному порту на каждую. Значения `listen` должны различаться. `-name zai` запускает только эту конфигурацию. Флаги и переменные окружения действуют на каждую запущенную конфигурацию, поэтому применяйте их вместе с `-name`.
- `scan` и `check-config` работают с одной конфигурацией: если в файле их несколько, укажите `-name`. `status` проверяет работоспособность каждой конфигурации файла.
- `ailter serve -explain` печатает каждое итоговое значение и его происхождение: `source code` (значение по умолчанию из кода), `_default`, имя конфигурации, `env NAME` или `flag -name`. Заодно проверяет конфиг, как `-check`.

```
ailter serve -explain -config config.jsonc -name zai
```
```
[zai]
...
cache_mb = 64               (source code)
...
listen = "127.0.0.1:8787"   (zai)
...
max_body_mb = 8             (_default)
...
```

### Прокси и VPN

По умолчанию запросы уходят напрямую (или через `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`, если они заданы). Объект `network` меняет это поведение:

| Поле | По умолчанию | Значение |
|---|---|---|
| `network.proxy` | `"env"` | `"env"` - использовать переменные окружения, `"none"` - напрямую, либо URL: `http://`, `https://`, `socks5://`, `socks5h://` (допустимо `user:pass@`; `socks5h` разрешает имена на стороне прокси) |
| `network.bind` | `""` | имя интерфейса (`tun0`, `wg0`, `Ethernet 2`) или локальный IP. Все исходящие соединения идут через него |
| `network.ca_file` | `""` | дополнительный PEM-пакет CA для корпоративной TLS-инспекции, добавляется к системным CA |
| `network.dial_timeout_ms` | `10000` | таймаут подключения, не менее 100 |

HTTP-прокси с логином (в лог пишется предупреждение, если прокси не на этой машине и использует обычный `http://`):

```json
{"default": {"network": {"proxy": "http://user:password@proxy.example.com:3128"}}}
```

SSH-туннель как SOCKS-прокси: выполните `ssh -D 1080 user@server`, затем

```json
{"default": {"network": {"proxy": "socks5h://127.0.0.1:1080"}}}
```

Корпоративный прокси из окружения, с корневым сертификатом компании:

```json
{"default": {"network": {"proxy": "env", "ca_file": "/etc/ssl/corp-root.pem"}}}
```

WireGuard или OpenVPN: если VPN маршрутизирует весь трафик, AIlter не нуждается в настройках. `bind` нужен для split-туннелей и хостов с несколькими интерфейсами и работает как kill switch: интерфейс ищется при каждом соединении, поэтому переподключение с новым адресом не проблема, но пока интерфейс отсутствует или опущен, запросы завершаются ошибкой 502 и никогда не уходят по обычному маршруту.

```json
{"default": {"network": {"bind": "wg0"}}}
```

В публичной сети Wi-Fi используйте VPN, либо прокси по `https://`, либо SSH-туннель; избегайте обычного `http://`-прокси с паролем. Разрешение имени хоста upstream выполняется системным резолвером; `socks5h` или VPN с полным туннелем не выпускают его в локальную сеть.

`ailter check-config` показывает действующий блок `network` с замаскированными учётными данными (`***`).

#### Windows

Используйте имя адаптера из `ipconfig`, например `"bind": "Ethernet 2"`, или IP-адрес адаптера.

#### Linux и macOS

Используйте имя интерфейса из `ip link` (Linux) или `ifconfig` (macOS), например `wg0`, `tun0` или `utun3`, либо IP-адрес интерфейса.

### Логи и аудит

По умолчанию лог идёт в stderr. `log.path` направляет его в файл (режим 0600, родительский каталог создаётся, запись в конец); файл ротируется по размеру: при достижении `log.max_mb` (по умолчанию 10) он сдвигается в `<path>.1`, `.2`, ... до `log.keep` файлов (по умолчанию 3, диапазон 1..20), самый старый удаляется. Если файл не удаётся открыть, прокси завершается с кодом 1.

```json
{"default": {"log": {"path": "/home/me/.local/state/ailter/ailter.log", "max_mb": 10, "keep": 3}}}
```

Сообщения и логи содержат имена сущностей и JSON-пути, но никогда не значения, кроме одного включаемого вручную исключения (ниже). `audit.path` - каталог (создаётся при отсутствии), в котором лежит JSONL-файл аудита `audit.jsonl` (режим 0600, один раз ротируется при `audit.max_mb`). Раньше `audit.path` был самим файлом: путь, который указывает на существующий обычный файл или оканчивается на `.jsonl`, `.json` или `.log`, теперь вызывает ошибку конфигурации с просьбой указать каталог; `audit.detail` добавляет по одной записи на находку (`entity`, `ph`, `path`, `len`), а `audit.fingerprint` - 8-hex HMAC `fp` на значение (случайный ключ на процесс). `ph` - плейсхолдер, подставленный в запрос, например `[PHONE_3]`; его нумерация начинается заново в каждом запросе, поэтому для связи значения между запросами используйте `fp`, а не `ph`. При включённом `audit.replacements` `fp` пишется, даже если `audit.fingerprint` выключен.

Файл аудита - JSONL, одна строка на запрос со всеми его записями. Одна строка таблицы на запись:

```bash
jq -r '.req as $r | .items[]? | [$r, .entity, .ph, .path, .len, .fp] | @tsv' audit/audit.jsonl
```

Поле `findings` информационной строки лога - счётчик по одному запросу, например `findings=map[ip:1 phone:20 token:139]`. Агенты отправляют всю историю с каждым ходом, поэтому одни и те же значения считаются заново в каждом запросе; числа показывают, сколько найдено в этом запросе, а не сколько существует разных значений.

#### Файл замен (`audit.replacements`)

Предупреждение: при `audit.replacements` в файле лежат настоящие секреты и персональные данные открытым текстом, то есть исходные значения, которые AIlter заменил. Это единственное место, где AIlter пишет найденное значение на диск. Включайте только для настройки фильтров на своём трафике, держите файл закрытым (режим 0600, не кладите его в синхронизируемую или общую папку), удалите его, когда закончите, и никому не отправляйте, в том числе в отчёте об ошибке.

`"replacements": true` в `audit` (по умолчанию `false`, только с перезапуском, как все `audit.*`) пишет каждую замену во второй файл в каталоге аудита: `<audit.path>/audit.replacements.jsonl`, рядом с `audit.jsonl`. Ротация та же, что у файла аудита (`audit.max_mb`, по умолчанию 50, один ротированный файл `<path>.1`), режим 0600. Нужен `audit.path`; без него запуск завершается ошибкой конфигурации (код 2). Параметр включает `fp` в записях аудита, поэтому `audit.fingerprint` не нужен. Если несколько конфигураций используют один `audit.path`, включите `fingerprint` или `replacements` у первой: поздняя конфигурация с `replacements` при первой без обоих получает свой ключ, её коды `fp` не совпадут с файлом аудита, а в лог пишется предупреждение.

```json
{"default": {"audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true, "replacements": true}}}
```

Одна строка на замену:

```
<HMAC>:<module>:<placeholder>:<value>
```

- `HMAC`: 8 hex-символов, HMAC-SHA256 значения со случайным ключом на процесс. Совпадает с `fp` записей аудита (пишется при включённом `audit.fingerprint` или `audit.replacements`), поэтому файл аудита говорит, где было значение (`path`, `len`, `ph`, `entity`), а этот файл - каким оно было: `grep 9f2c1a0b audit/audit.replacements.jsonl`.
- `module`: имя сущности (`token`, `phone`).
- `placeholder`: точный текст, подставленный в запрос, например `[PHONE_1]`. Нумерация начинается заново в каждом запросе. Пользовательский формат `placeholder` может содержать `:`, тогда строка неоднозначна; значение всегда последнее поле.
- `value`: исходное значение в одной строке, с экранированием `\\`, `\n` и `\r`, обрезанное до 4096 байт с `...`.

Тройка (module, placeholder, value) пишется один раз за процесс, потому что агенты отправляют историю с каждым ходом. Файл пишется и в `dry_run` (что было бы заменено), и для действий `block`.

```bash
tail -f ~/.local/state/ailter/audit/audit.replacements.jsonl
grep ':phone:' ~/.local/state/ailter/audit/audit.replacements.jsonl
```

Где лог по умолчанию:

- Windows: нет, пока не задан `log.path`; стартовый конфиг предлагает `%LOCALAPPDATA%\ailter\ailter.log` в закомментированном примере.
- Linux со службой systemd выше: journald (`journalctl --user -u ailter`), если не задан `log.path`. Предлагаемый файл: `~/.local/state/ailter/ailter.log`.
- macOS с plist выше: `~/Library/Logs/ailter.log`, если не задан `log.path`. Предлагаемый файл: `~/.local/state/ailter/ailter.log`.
- Запуск на переднем плане в любой ОС: терминал (stderr).

### Ограничения по размеру и времени

| Поле | По умолчанию | Значение |
|---|---|---|
| `max_body_mb` | `64` | максимальный размер тела запроса, 1..1024 МБ; больший отклоняется с кодом 413, ничего не пересылается. Это же предел для восстановления JSON-ответа (больший ответ пропускается без восстановления, в лог пишется предупреждение) |
| `scan_timeout_ms` | `3000` | время на сканирование одного запроса, не меньше 100; при превышении запрос отклоняется с кодом 503 |
| `cache_mb` | `64` | кэш результатов сканирования; `0` отключает его |
| `json.embedded_depth` | `3` | глубина разбора JSON внутри строк, 0..5 |

```json
{"default": {"max_body_mb": 128, "scan_timeout_ms": 5000}}
```

### Ошибки

Запросы работают по принципу fail-closed: тело запроса, которое не удалось прочитать (400, `cannot read the request body`), блокировка, таймаут сканирования (503), паника в модуле (500), сжатое, multipart или не-UTF-8 тело (415) либо слишком большое тело (413) возвращают Anthropic/OpenAI-совместимую ошибку, и ничего не пересылается:

```json
{"type":"error","error":{"type":"ailter_blocked","message":"AIlter: request blocked: token at messages[3].content[0].text","entities":["token"]}}
```

## Удаление

### Windows

#### Установщик

Параметры → Приложения → AIlter → Удалить (убирает файлы, задачу входа и запись в PATH).

#### Скрипт PowerShell

Подходит и для zip, распакованного в папку по умолчанию:

```powershell
irm https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.ps1 | iex
```

Выполняет `ailter uninstall` (убирает задачу входа), удаляет `%LOCALAPPDATA%\ailter` (каталог меняется через `AILTER_INSTALL_DIR`; лог по умолчанию лежит там же) и убирает папку из PATH пользователя. Для нестандартного `AILTER_INSTALL_DIR` удаляются только `ailter.exe` и `ailter.log*`; если в папке есть другие файлы, она (и запись в PATH) остаётся. Конфиг в `%APPDATA%\ailter` остаётся.

#### Zip или Go (вручную)

Zip в другом месте или `go install`. В PowerShell:

```powershell
ailter uninstall                                # остановить и удалить задачу планировщика
Remove-Item -Recurse $env:LOCALAPPDATA\ailter   # исполняемый файл (установка из zip) и лог по умолчанию
Remove-Item -Recurse $env:APPDATA\ailter        # конфиг, по желанию
Remove-Item "$(go env GOPATH)\bin\ailter.exe"  # только если ставили через go install
```

Если добавляли папку в PATH пользователя, уберите её оттуда.

### Linux и macOS

#### Скрипт

```bash
curl -fsSL https://raw.githubusercontent.com/dv-proj/ailter/main/scripts/uninstall.sh | sh
```

Удаляет `~/.local/bin/ailter` (каталог меняется через `AILTER_INSTALL_DIR`) или, если там нет, `ailter` из `PATH`; для системного каталога выводит команду `sudo rm`. Если `install.sh` создал фоновую службу (unit systemd user или агент launchd), скрипт сначала останавливает и удаляет её; конфиг и логи остаются.

#### Вручную

`sudo rm /usr/local/bin/ailter` после ручной установки архива или `rm ~/.local/bin/ailter` после установки скриптом.

#### Удаление фоновой службы

Сделайте это в первую очередь, если создавали файл службы.

Linux (systemd):

```bash
systemctl --user disable --now ailter
rm ~/.config/systemd/user/ailter.service
systemctl --user daemon-reload
```

macOS (launchd):

```bash
launchctl bootout gui/$(id -u)/io.github.dv-proj.ailter
rm ~/Library/LaunchAgents/io.github.dv-proj.ailter.plist
```

### Go (любая ОС)

`rm "$(go env GOPATH)/bin/ailter"` в Linux и macOS, `Remove-Item "$(go env GOPATH)\bin\ailter.exe"` в Windows.

### Файлы конфигурации, лога и аудита

Удаление не трогает ваши файлы конфигурации, лога, замен и аудита (кроме лога Windows по умолчанию: `uninstall.ps1` удаляет его вместе с папкой). Они там, куда указывают `config`, `log.path` и каталог `audit.path` (в нём же файл замен). Если они не нужны, удалите их вручную:

- Windows: `Remove-Item -Recurse $env:APPDATA\ailter` (конфиг) и `Remove-Item -Recurse $env:LOCALAPPDATA\ailter` (лог по умолчанию).
- Linux и macOS: `rm -r ~/.config/ailter ~/.local/state/ailter`.
- Лог службы в macOS: `rm ~/Library/Logs/ailter.log`.

## Известные проблемы

Это особенности текущей версии, которые встречаются редко или трудно устранимы. Каждая сделана намеренно или ещё не исправлена; ни одна не ломает запрос.

- **Числа возвращаются строками.** Целое число JSON из 10 и более цифр, которое было вырезано, уходит upstream строкой (`"[PHONE_1]"`). Ответ восстанавливает цифры, но поле остаётся строкой, поэтому инструмент, ожидающий число, может получить другой тип. `min_digits` не действует на числа JSON: целое короче 10 цифр никогда не сканируется.
- **Секреты `key=value` без кавычек.** `DB_PASSWORD=correct horse battery staple` (значение с пробелами без кавычек) обрезается на первом слове или не находится; значение короче 8 символов не находится. Возьмите значение в кавычки или добавьте сущность `custom`.
- **Base64-блобы.** Строка из 256 и более base64-символов пропускается как блоб, кроме значений под секретным ключом и случаев, когда она декодируется в блок PEM. Секрет, закодированный в base64 иным способом (токен внутри закодированного JSON-файла), не находится.
- **Окно консоли фоновой задачи (Windows).** Задача, созданная `install`, запускает консольную программу. Планировщик заданий помечает задачу скрытой, что скрывает её в окне Планировщика, а не консоль, поэтому после входа может остаться открытым окно консоли. Закрытие этого окна останавливает прокси. Задача запускает `ailter serve ... -hide-console` (скрытый флаг, который прячет консоль, если ею владеет процесс), поэтому окно должно исчезнуть сразу после старта; короткая вспышка всё же возможна. Задачи, созданные старыми версиями, сохраняют консоль, пока вы не выполните `ailter install` снова. Проверено не на всех версиях Windows.
- **Строки, похожие на версии.** Число из четырёх частей, например `1.2.3.4`, читается как IP-адрес, когда модуль `ip` включён. Общее адресное пространство `100.64.0.0/10` считается частным и сохраняется.
- **Потоки Responses API.** Плейсхолдеры, разбитые между событиями `delta` OpenAI Responses API (Codex CLI), восстанавливаются. Проверено на записанных формах событий, а не на настоящем клиенте. Чередующиеся потоки одного типа событий делят один буфер.
- **Значок в трее.** Ему нужен `status_listen` в конфиге, иначе он показывает, что порт статуса выключен. Значок и меню проверены только модульными тестами и кросс-сборкой, на настоящем рабочем столе пока нет. Трея для macOS нет. В Linux нужна среда рабочего стола с поддержкой StatusNotifier.

## Ограничения

Заголовки, путь URL и query не сканируются и не изменяются. Нет обнаружения на стороне ответов, нет режима forward/MITM и нет опции fail-open; смена конфига применяется командой `ailter reload` (кроме `listen`, `upstream`, `log`, `audit`, `status_listen`) или перезапуском. См. раздел 1 спецификации.

## Разработка

### Инструменты и тесты

Основные команды описаны в `Taskfile.yml` и запускаются через [Task](https://taskfile.dev) (`task --list` показывает все). Установка любым способом:

```bash
go install github.com/go-task/task/v3/cmd/task@latest   # любая ОС с Go
brew install go-task/tap/go-task                         # macOS / Linux
winget install Task.Task                                 # Windows
sh -c "$(curl --location https://taskfile.dev/install.sh)" -- -d -b ~/.local/bin   # готовый бинарник, Go не нужен
```

Или скачайте готовый бинарник со [страницы релизов Task](https://github.com/go-task/task/releases).

Удаление Task: `rm "$(go env GOPATH)/bin/task"`, `brew uninstall go-task` или `winget uninstall Task.Task` - в зависимости от способа установки.

```bash
task test           # go test ./...
task test:q         # то же, печатает только сбои
task test:race      # с детектором гонок (как в CI)
task test:windows   # из WSL: тесты как процессы Windows
task check          # vet + lint + тесты с -race (что проверяет CI)
```

Сборка, такая же как в релизе (`scripts/build.sh`, его же использует `.github/workflows/release.yml`): только бинарники, в `build/<os>_<arch>/` (папка в `.gitignore`). Версия берётся из последнего git-тега; `VERSION=1.2.3` её меняет. Задачи вложены: всё, затем ОС, затем платформа, затем один бинарник.

```bash
task build:all                           # всё сразу: Windows, Linux, macOS
task build:windows                       # одна ОС (также build:linux, build:macos)
task build:windows:amd64                 # одна платформа ОС (amd64 или arm64)
task build:windows:amd64:ailter-tray     # один бинарник (ailter или ailter-tray; для macOS только ailter)
task build:list                          # цели os/arch
task build:clean                         # удалить build/
```

Архивы как в релизе (tar.gz, для Windows zip) кладёт в `build/dist/` отдельная задача, которая сначала собирает бинарники: `task pack`, `task pack GOOS=linux`, `task pack GOOS=linux GOARCH=arm64` (для Windows нужен `zip` или `python3`).

Программа для значка в трее есть только для Windows и Linux. Установщик Windows собирается из `build/windows_<arch>/` в Inno Setup 6 (команда `ISCC` указана в `installer/ailter.iss`).

Без Task:

```bash
go vet ./... && go test ./...
go test ./internal/filter -run xxx -bench .
```

### Релизы и версии

Версия берётся из git-тега `vX.Y.Z`, а не из имени ветки.

1. При слиянии pull request в `main` workflow `auto-version.yml` выбирает версию и отправляет тег:
   - тег `vX.Y.Z`, уже стоящий на последнем коммите pull request (или на коммите слияния), используется как есть, новый тег не создаётся;
   - иначе последний тег повышается по метке pull request: `release:major`, `release:minor`, а по умолчанию растёт номер патча;
   - метка `release:skip` отключает создание тега.
2. Отправка тега запускает `release.yml`: тесты, сборка архивов и обоих установщиков Windows, черновик релиза `vX.Y.Z` с `SHA256SUMS.txt`. Черновик публикуется вручную на GitHub; опубликованный релиз больше не изменяется.
3. Чтобы выпустить релиз вручную, отправьте тег самостоятельно (`git tag v1.2.0 && git push origin v1.2.0`) или запустите workflow «Release» вручную с указанием версии. Повторная отправка того же тега заменяет черновик и его описание.

Бинарники релиза несут тег как версию: `ailter version`. Сборка через `go install ...@vX.Y.Z` показывает тег (`v0.5.1`); архивы и установщики релиза показывают его без `v` (`0.5.1`). Локальная сборка показывает `dev` или ближайший тег, если собрана из помеченного тегом коммита.

Тег отправляется токеном из секрета репозитория `ACTIONS` (персональный токен): теги, отправленные стандартным `GITHUB_TOKEN`, не запускают другие workflow.

### Добавление сущности (код на Go)

Это доработка исходного кода для разработчиков: нужен Go и пересборка `ailter`, это не параметр конфигурации (для своих литералов и шаблонов используйте `custom` в конфиге). Реализуйте `filter.Module` (`Name`, `Find`; опционально `filter.Prefilter`) в `internal/modules/`, затем добавьте `Spec` в каталог в `modules.go` (имя, метка, приоритет, нормализация для списков allow, структура параметров со значениями по умолчанию и `Doc`: одна короткая строка о том, что сущность находит). Если параметры в примере должны отличаться от значений по умолчанию (например, у `module_host` по умолчанию нет хостов), задайте `ExampleParams`. Стартовый конфиг подхватит сущность сам.

## Лицензия

MIT. Текст лицензии в файле [LICENSE](../LICENSE).
