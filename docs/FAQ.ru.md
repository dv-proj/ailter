# Частые вопросы

Вопросы, которые возникли при настройке AIlter с AI-агентами. Прокси фильтрует только тот трафик, который клиент отправляет ему, поэтому он рассчитан на консольные клиенты, у которых можно поменять базовый адрес API (Claude Code CLI, Codex CLI, Aider и похожие). Всё описанное ниже проверено на консольном клиенте Claude Code (`claude`) в Windows с конфигом `anthropic` из стартового конфига; другие клиенты и провайдеры на живых аккаунтах не проверялись.

Основной текст на английском: [FAQ.md](FAQ.md). Полное руководство: [MANUAL.ru.md](MANUAL.ru.md).

- [Какие клиенты работают через AIlter?](#какие-клиенты-работают-через-ailter)
- [Как проверить Claude Code в Windows?](#как-проверить-claude-code-в-windows)
- [PowerShell печатает путь к claude.exe и ничего не запускает](#powershell-печатает-путь-к-claudeexe-и-ничего-не-запускает)
- [Работает ли через прокси десктопное приложение Claude?](#работает-ли-через-прокси-десктопное-приложение-claude)
- [PowerShell пишет, что "claude" не распознано](#powershell-пишет-что-claude-не-распознано)
- [Может ли Claude Code работать не только с Anthropic?](#может-ли-claude-code-работать-не-только-с-anthropic)
- [Откуда в логе dry_run?](#откуда-в-логе-dry_run)
- [Почему в логе пусто в "blocked"?](#почему-в-логе-пусто-в-blocked)
- [Почему в запросах Claude Code так много находок?](#почему-в-запросах-claude-code-так-много-находок)
- [Как увидеть, что AIlter заменил?](#как-увидеть-что-ailter-заменил)

## Какие клиенты работают через AIlter?

Клиенты, которые работают на вашей машине и шлют запросы к API по адресу, который можно поменять: обычно это консольные клиенты и скрипты. Клиенту указывают локальный порт конфига вместо адреса провайдера; ключ API остаётся в клиенте. Клиенты, которые общаются с облаком своего вендора (чат-приложения, IDE-ассистенты со своим бэкендом, облачные сессии агентов), идут мимо прокси. Порты и пути по провайдерам: [Подключение агентов](MANUAL.ru.md#подключение-агентов).

## Как проверить Claude Code в Windows?

1. Запустите прокси с конфигом Anthropic (порт 8788 в стартовом конфиге). Для первого запуска используйте `dry_run`: тело уходит без изменений, а лог показывает, что было бы скрыто.

   ```powershell
   $env:AILTER_MODE = "dry_run"; ailter -name anthropic
   ```

   Если AIlter уже запускается при входе (`ailter install`), проверьте его командой `ailter status`.

2. Проверьте, что порт отвечает. Ответ должен быть `{"status":"ok"}`.

   ```powershell
   curl.exe http://127.0.0.1:8788/_ailter/health
   ```

3. Во втором окне PowerShell запустите Claude Code через прокси:

   ```powershell
   $env:ANTHROPIC_BASE_URL = "http://127.0.0.1:8788"; claude
   ```

4. Отправьте сообщение. В окне AIlter (или в `%LOCALAPPDATA%\ailter\ailter.log` для задачи при входе) на каждый запрос появляется строка `msg=request`. Сообщение с фейковым значением, например `test@example.com`, добавляет находку.

5. Когда находки выглядят правильно, перезапустите AIlter без `dry_run` (см. [Откуда в логе dry_run?](#откуда-в-логе-dry_run)).

Чтобы адрес сохранился для новых окон, сохраните его для пользователя:

```powershell
setx ANTHROPIC_BASE_URL http://127.0.0.1:8788
```

## PowerShell печатает путь к claude.exe и ничего не запускает

Путь в кавычках для PowerShell это строка, поэтому он печатается, а не запускается. Используйте оператор вызова: `& "C:\path\to\claude.exe"`. `claude.exe` в `C:\Program Files\WindowsApps\Claude_...` это десктопное приложение Claude из Microsoft Store, а не консольный клиент Claude Code; см. следующие два вопроса.

## Работает ли через прокси десктопное приложение Claude?

Чат нет: он ходит напрямую на claude.ai и не читает `ANTHROPIC_BASE_URL`. Облачные сессии Code выполняются на серверах Anthropic и ваш прокси тоже не видят. Локальные сессии вкладки Code запускают Claude Code и читают `env` из `%USERPROFILE%\.claude\settings.json`:

```json
{"env": {"ANTHROPIC_BASE_URL": "http://127.0.0.1:8788"}}
```

Передаёт ли приложение это значение дальше и используется ли оно при входе по подписке claude.ai, не проверялось. Полностью перезапустите приложение и посмотрите, есть ли запросы в логе AIlter; если их нет, а ответы приходят, трафик идёт мимо прокси. Сессия Code, которая работает в WSL, читает `~/.claude/settings.json` внутри WSL, и `127.0.0.1` оттуда достаёт до AIlter в Windows только в режиме сети WSL `mirrored`. Для надёжной проверки используйте консольный клиент.

## PowerShell пишет, что "claude" не распознано

Консольный клиент Claude Code не установлен или его папки нет в PATH. Проверьте файл:

```powershell
Test-Path "$env:USERPROFILE\.local\bin\claude.exe"
```

Если `False`, установите клиент (если запуск скриптов запрещён, сначала выполните `Set-ExecutionPolicy -Scope Process Bypass`):

```powershell
irm https://claude.ai/install.ps1 | iex
```

Если файл есть, но команда всё равно не находится, добавьте папку в PATH пользователя и откройте новое окно:

```powershell
[Environment]::SetEnvironmentVariable("Path", [Environment]::GetEnvironmentVariable("Path","User") + ";$env:USERPROFILE\.local\bin", "User")
```

## Может ли Claude Code работать не только с Anthropic?

Да, с провайдерами, у которых есть API, совместимый с Anthropic: DeepSeek, Z.ai (GLM), Alibaba (Qwen), Moonshot (Kimi), MiniMax и другими. Claude Code берёт базовый адрес из `ANTHROPIC_BASE_URL`, а ключ провайдера из `ANTHROPIC_AUTH_TOKEN`; модель задаётся через `ANTHROPIC_MODEL` или так, как пишет документация провайдера. Через AIlter базовый адрес это локальный порт этого провайдера плюс его путь Anthropic, например для Z.ai:

```powershell
$env:ANTHROPIC_BASE_URL = "http://127.0.0.1:8791/api/anthropic"; claude
```

Порты и пути всех провайдеров: [Подключение агентов](MANUAL.ru.md#подключение-агентов). Провайдеров только с API в стиле OpenAI (OpenAI, Mistral, xAI) Claude Code напрямую использовать не может. На живом аккаунте проверялся только конфиг Anthropic.

## Откуда в логе dry_run?

Режим по умолчанию `enforce`. `mode=dry_run` в строке `ailter started` берётся из переменной `AILTER_MODE`, флага `-mode` или `"mode"` в конфиге. `$env:AILTER_MODE = "dry_run"` действует до закрытия окна PowerShell, поэтому каждый следующий `ailter` в этом окне работает в `dry_run`. Посмотрите, откуда взято значение:

```powershell
ailter serve -name anthropic -explain
```

Затем уберите источник: `Remove-Item Env:AILTER_MODE` для текущего окна, `[Environment]::SetEnvironmentVariable("AILTER_MODE", $null, "User")` для сохранённой переменной или строку `"mode"` в `%APPDATA%\ailter\config.jsonc`. После перезапуска в логе будет `mode=enforce` и не будет предупреждения `dry_run: requests are forwarded UNFILTERED`.

## Почему в логе пусто в "blocked"?

В `blocked` попадают сработавшие сущности с действием `block`. У каждой указанной сущности действие `redact`, если вы не задали `block` (строка `ailter started` показывает `email=redact/80` и так далее для включённых сущностей): найденные значения заменяются, а запрос идёт дальше, поэтому в строке `outcome=forwarded`, числа в `findings` и `blocked=[]`. Чтобы запрос отклонялся, задайте действие модуля в конфиге и выполните `ailter reload`:

```jsonc
"anthropic": {
  "modules": {"token": "block"}
}
```

Заблокированный запрос получает 403 `ailter_blocked`, а в логе будет `outcome=blocked blocked=[token]`. С агентами используйте `block` осторожно: Claude Code отправляет весь контекст в каждом запросе, поэтому значение в нём блокирует каждый запрос и агент перестаёт работать. Для агентов обычно оставляют `redact`, а `block` ставят только на то, что не должно появляться никогда, например `private_key`.

## Почему в запросах Claude Code так много находок?

Каждый запрос несёт системный промпт и контекст: CLAUDE.md, git status, содержимое уже прочитанных файлов. Находятся и email из git, и похожие на телефон или ИНН числа в коде, и токены в конфигах. Перед переходом на `enforce` посмотрите значения (вывод только локальный) и сохраните нужные через `allow` или `exclude`:

```powershell
ailter scan -show notes.md
```

## Как увидеть, что AIlter заменил?

Есть три уровня, от безопасного к чувствительному.

1. Счётчики. В информационной строке лога есть `findings=map[ip:1 phone:20 token:139]`: сколько значений каждой сущности найдено в этом запросе. Агенты отправляют всю историю с каждым ходом, поэтому одни и те же значения считаются заново в следующем запросе; числа относятся к запросу, а не к разным значениям.

2. Где лежит значение. Файл аудита с `detail` и `fingerprint` перечисляет сущность, плейсхолдер (`ph`), JSON-путь, длину и 8-hex код (`fp`) каждой находки, по-прежнему без значений:

   ```jsonc
   "audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true, "fingerprint": true}
   ```

   Одинаковый `fp` значит одно и то же значение в пределах одного запуска процесса (нумерация плейсхолдеров начинается заново в каждом запросе, поэтому `ph` для этого не годится). В файле одна строка на запрос; одна строка таблицы на находку:

   ```bash
   jq -r '.req as $r | .items[]? | [$r, .entity, .ph, .path, .len, .fp] | @tsv' /home/me/.local/state/ailter/audit/audit.jsonl
   ```

   Чтобы получить пути одного значения:

   ```bash
   jq -r '.items[]? | select(.fp == "9f2c1a0b") | .path' /home/me/.local/state/ailter/audit/audit.jsonl
   ```

3. Сами значения. `audit.replacements` пишет каждую замену, с исходным значением открытым текстом, во второй файл в каталоге аудита. В нём настоящие секреты и персональные данные: включайте только для настройки фильтров, держите файл закрытым, потом удалите и никому не показывайте.

   ```jsonc
   "_default": {
     "audit": {"path": "/home/me/.local/state/ailter/audit", "detail": true, "replacements": true}
   }
   ```

   Настройка читается при запуске, поэтому перезапустите AIlter. Затем следите за файлом или ищите в нём:

   ```bash
   tail -f ~/.local/state/ailter/audit/audit.replacements.jsonl
   grep ':phone:' ~/.local/state/ailter/audit/audit.replacements.jsonl
   ```

   Чтобы очистить файл при работающем AIlter, обрежьте его, а не удаляйте: `: > ~/.local/state/ailter/audit/audit.replacements.jsonl`. В Linux работающий AIlter держит удалённый файл открытым и продолжает писать в него, поэтому `rm` не освобождает место, а новые данные не видны; в Windows файлы нельзя удалить, пока AIlter работает. То же относится к `audit.jsonl` и логу.

   Строка имеет вид `<HMAC>:<module>:<placeholder>:<value>`, например `9f2c1a0b:phone:[PHONE_1]:+7 900 123-45-67`. Первое поле - это `fp` записи аудита (при включённом `audit.replacements` `fp` пишется и без `"fingerprint": true`), так что от пути в файле аудита к значению переходят по коду:

   ```bash
   grep 9f2c1a0b ~/.local/state/ailter/audit/audit.replacements.jsonl
   ```

   Подробности в разделе [Логи и аудит](MANUAL.ru.md#логи-и-аудит).

## Трей, "ailter reload" или "ailter stop" ничего не видят, почему?

Все три обращаются к AIlter через порт статуса, а он выключен, пока не задан `status_listen`. Он остаётся выключенным, если конфиг создан старым установщиком или без порта либо если вы ответили No на "Switch the status port on". Тогда трей показывает "status port is off", а `ailter reload` и `ailter stop` завершаются с кодом 2.

Добавьте ключ в `%APPDATA%\ailter\config.jsonc` (`~/.config/ailter/config.jsonc` в Linux и macOS), внутрь существующего блока `_default` или отдельным блоком:

```jsonc
"_default": { "status_listen": "127.0.0.1:8786" }
```

Перезапустите AIlter: перезагрузка конфига `status_listen` не применяет. Затем проверьте:

```bash
curl http://127.0.0.1:8786/_ailter/health
```

Должен прийти ответ `200 {"status":"ok"}`. Если трей работает в Windows, а AIlter в WSL2, Windows должна достучаться до порта WSL2 через проброс localhost (см. примечание про WSL2 в [Порт статуса и значок в трее](MANUAL.ru.md#порт-статуса-и-значок-в-трее)); проверьте из PowerShell:

```powershell
curl.exe -s http://127.0.0.1:8786/_ailter/health
```
