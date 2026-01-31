# Tuk-Tuk

HTTP-сервис для временного предоставления доступа через Kerio Control firewall по секретным парам слов.

## Принцип работы

Пользователь вводит две секретные фразы → сервис проверяет их корректность → IP пользователя добавляется в указанные группы Kerio Control на заданное время → по истечению времени доступ автоматически удаляется.

## Возможности

- **Временный доступ**: IP добавляется в группы на определенное время (по умолчанию 1 час)
- **Защита от брутфорса**: после 5 неудачных попыток за час IP автобанится на 24 часа
- **Автоочистка**: истекшие доступы и баны удаляются автоматически (каждую минуту)
- **Персистентность**: состояние сохраняется в файлах (permissions.txt, bans.txt)
- **X-Forwarded-For**: корректная работа за reverse proxy

## Установка

```bash
# Клонировать репозиторий
git clone <repo-url>
cd tuk-tuk

# Установить зависимости
go mod download

# Собрать
go build -o tuk-tuk
```

## Настройка

### 1. Kerio Control

Создай группы IP-адресов в Kerio Control:

1. Открой **IP Address Groups** в веб-интерфейсе Kerio
2. Создай группы, например: `RDP-Access`, `SSH-Access`, `ban`
3. В **Traffic Rules** добавь правила проброса портов с условием группы:
   - Порт назначения: 3389 (RDP) или 22 (SSH)
   - Условие: Source IP is in group `RDP-Access` или `SSH-Access`
   - Действие: NAT/Порт forward на внутренний сервер

Пример правила:
```
Источник: IP из группы "RDP-Access"
Порт: 3389
Назначение: 192.168.1.10:3389
Действие: Port Forward
```

### 2. Tuk-Tuk

Скопируй `config.example.yaml` → `config.yaml` или `~/.local/config/tuk-tuk.yaml`:

```yaml
port: 8080                    # HTTP порт
access_duration: 1h           # Время доступа
ban_duration: 24h             # Время бана
max_attempts: 5               # Попыток до бана
ban_group: "ban"              # Группа для банов

kerio:
  url: "https://192.168.1.1:4081"
  user: "admin"
  password: "password"
  insecure: true              # Игнорировать SSL (для self-signed)

secrets:
  - words: ["word1", "word2"]
    groups: ["RDP-Access", "SSH-Access"]
  - words: ["open", "sesame"]
    groups: ["VPN-Users"]

local_networks:               # Сети для /health endpoint
  - "192.168.0.0/16"
  - "10.0.0.0/8"
  - "127.0.0.0/8"

data:
  log_file: "tuk-tuk.log"
  permissions_file: "permissions.txt"
  bans_file: "bans.txt"
```

## Пример использования

**Сценарий:** Нужен временный доступ к RDP-серверу 192.168.1.50 из интернета.

### Настройка Kerio Control

1. Создать группу IP: `RDP-Temp-Access`
2. Создать правило NAT:
   ```
   Источник: IP из группы "RDP-Temp-Access"
   Порт: 3389
   Назначение: 192.168.1.50:3389
   Действие: Port Forward
   ```

### Настройка Tuk-Tuk

```yaml
secrets:
  - words: ["rabbit", "hole"]
    groups: ["RDP-Temp-Access"]

access_duration: 2h  # Доступ на 2 часа
```

### Использование

1. Пользователь открывает `http://tuk-tuk-server:8080`
2. Вводит: `rabbit` + `hole`
3. Его IP (например, 203.0.113.5) добавляется в группу `RDP-Temp-Access`
4. Kerio разрешает доступ к порту 3389 → 192.168.1.50
5. Пользователь подключается по RDP
6. Через 2 часа IP автоматически удаляется из группы, доступ закрывается

**Логи:**
```
[INFO] Access granted to 203.0.113.5 for groups [RDP-Temp-Access] until 2026-02-01T15:30:00Z
[INFO] Removed 203.0.113.5 from group RDP-Temp-Access (expired)
```

## Запуск

```bash
./tuk-tuk
```

Сервис запустится на порту 8080 (или указанном в конфиге).

## API

### GET /
Веб-интерфейс для ввода секретных слов.

### POST /check
Проверка секрета и выдача доступа.

**Запрос:**
```json
{
  "word1": "открой",
  "word2": "сезам"
}
```

**Ответ (успех):**
```json
{
  "ok": true
}
```

**Ответ (ошибка):**
```json
{
  "ok": false,
  "message": "Invalid secret"
}
```

### GET /health
Healthcheck (доступен только из локальных сетей).

**Ответ:**
```json
{
  "status": "ok"
}
```

## Структура проекта

```
.
├── config/         # Загрузка конфигурации
├── kerio/          # JSON-RPC клиент для Kerio Control API
├── manager/        # Логика доступа, банов, автоочистки
├── server/         # HTTP handlers и шаблоны
└── main.go         # Точка входа
```

## Логика работы

1. **Проверка секрета** (manager/access.go:51):
   - Проверяется, не забанен ли IP
   - Ищется соответствие пары слов в конфиге
   - При неудаче фиксируется попытка (5 попыток/час → бан)

2. **Выдача доступа**:
   - IP добавляется во все группы из конфига для данного секрета
   - Записывается время истечения
   - Логируется событие

3. **Автоочистка** (manager/access.go:230):
   - Раз в минуту проверяются истекшие доступы и баны
   - Удаляются из Kerio Control
   - Обновляются файлы состояния

## Требования

- Go 1.21+
- Kerio Control с API доступом
- Настроенные группы IP-адресов в Kerio Control

## Graceful Shutdown

При получении SIGINT/SIGTERM:
- Останавливается HTTP-сервер (таймаут 10 секунд)
- Закрывается соединение с Kerio
- Останавливается cleanup routine

## Безопасность

- Используй HTTPS через reverse proxy (nginx, traefik)
- Храни `config.yaml` с ограниченными правами (600)
- Настрой firewall для доступа только с доверенных сетей
- Мониторь `bans.txt` на предмет атак
