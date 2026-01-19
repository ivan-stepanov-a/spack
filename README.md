# spack

Утилита для генерации и приема сетевого трафика по UDP/TCP с контролем PPS, логированием статистики и проверкой целостности.
Версия 1.0.0
TEST

## Возможности

- режимы `send` и `recv`
- UDP и TCP (framing fixed)
- ограничение PPS
- контроль потерь/дубликатов/перепутанных пакетов
- пользовательский payload (random или текст из конфигурации)

## Сборка

```bash
go build ./cmd/spack
```

Или в конкретный путь:

```bash
go build -o bin/spack ./cmd/spack
```

## Запуск

### Отправитель

```bash
./spack -mode send -config send_config.json
```

Только TCP:

```bash
./spack -mode send -config send_config.json -proto tcp
```

### Получатель

```bash
./spack -mode recv -config recv_config.json
```

Только TCP:

```bash
./spack -mode recv -config recv_config.json -proto tcp
```

## Конфигурация

### send_config.json

```json
{
  "log_interval_seconds": 2,
  "global_duration_seconds": 0,
  "magic": "ERS1",
  "include_timestamp_ns": false,
  "targets": [
    {
      "name": "t1",
      "protocol": "udp",
      "host": "127.0.0.1",
      "port": 9000,
      "payload_size": 128,
      "payload_text": "hello",
      "pps": 1000,
      "workers": 2,
      "bind_ip": "",
      "source_port": 0,
      "packets_count": 0,
      "duration_seconds": 0,
      "tcp_connect_timeout_ms": 2000,
      "tcp_write_timeout_ms": 2000,
      "tcp_reconnect_seconds": 1,
      "tcp_framing": "fixed"
    }
  ]
}
```

`payload_text` — если задан, payload заполняется повторением этого текста до `payload_size`.

### recv_config.json

```json
{
  "log_interval_seconds": 2,
  "magic": "ERS1",
  "known_targets": ["t1"],
  "listeners": [
    {
      "name": "l1",
      "protocol": "udp",
      "bind_ip": "0.0.0.0",
      "port": 9000,
      "tcp_framing": "fixed",
      "payload_size": 128
    }
  ]
}
```

## Тесты

```bash
go test ./...
```
