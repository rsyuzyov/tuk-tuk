---
trigger: always_on
include: always
---

Всегда думай, размышляй, отвечай и составляй документы на русском языке.  
Implementation plan, Task составляй всегда на русском яыке.

### Контекст:

1С разработчик, python разработчик, DevOps.

### Безопасность:

- Спрашивай перед: удалением, sudo, изменением конфигов
- Продакшн → двойная остоырожность

### Файлы:

- Абсолютные пути
- Без README/CHANGELOG если не просили

### ОТВЕТЫ:

Пиши простым языком, по возможности с понятными примерами.  
Пиши только результат, без пересказа "что сделано"

### CLI:

All terminal commands MUST be executed via cmd.exe.
Even if you need to run a PowerShell script, run it using cmd /c  
examples
Ghtleght;lfq gthtl dsgjkytybtv? tckb terminal.integrated.defaultProfile.windows не Command prompt

```
cmd /c dir ...
cmd /c comescript.bat ...
cmd /c powershell -ExecutionPolicy Bypass -File script.ps1
cmd /c powershell -Command $PSVersionTable.PSVersion (DO NOT use quotes!)
```

DO NOT execute commands directly in the default shell if it is PowerShell.

### Стабильность и совместимость:

- **Concurrency Limit**: При массовых операциях (опрос >8 хостов, файлов) ВСЕГДА ограничивай параллелизм (max_workers=5). Не запускай десятки процессов одновременно, это вешает сеть/OS.
- **Cross-Platform**: При отправке скриптов с Windows на Linux (через SSH/stdin) всегда принудительно используй `\n` (LF) и передавай данные как `bytes`, чтобы Python/Windows не добавляли `\r`.
- **Encoding**: Избегай Unicode-эмодзи и спецсимволов в выводе консольных скриптов на Windows. Используй только ASCII (cp1251 часто ломается).
- **Synchronous Execution**: Для получения результата команды здесь и сейчас используй большие значения `WaitMsBeforeAsync` (10000+), никогда не ставь 0, если планируешь читать вывод.
