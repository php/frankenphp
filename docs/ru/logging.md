---
title: Логирование в FrankenPHP с помощью frankenphp_log() и Caddy
description: Записывайте структурированные логи из PHP с помощью frankenphp_log() или error_log() в FrankenPHP, передавая их через систему логирования Caddy в формате JSON для Datadog, Loki или Elastic.
---

# Логирование

> [!TIP]
> Логирование является лишь частью средств наблюдаемости FrankenPHP. Полную картину, включая мониторинг в реальном времени и метрики, см. на странице [Наблюдаемость](observability.md).

FrankenPHP интегрируется с [системой логирования Caddy](https://caddyserver.com/docs/logging).
Вы можете записывать сообщения с помощью стандартных функций PHP или использовать специальную функцию `frankenphp_log()`
с расширенными возможностями структурированного логирования.

## `frankenphp_log()`

Функция `frankenphp_log()` позволяет записывать структурированные логи напрямую из вашего PHP-приложения,
что значительно упрощает их передачу в такие платформы, как Datadog, Grafana Loki или Elastic, а также поддержку OpenTelemetry.

Внутри `frankenphp_log()` использует [пакет Go `log/slog`](https://pkg.go.dev/log/slog), чтобы предоставить широкие возможности
логирования.

Эти логи содержат уровень серьезности и необязательные контекстные данные.

```php
function frankenphp_log(string $message, int $level = FRANKENPHP_LOG_LEVEL_INFO, array $context = []): void
```

### Параметры

- **`message`**: Строка сообщения лога.
- **`level`**: Уровень серьезности лога. Может быть любым целым числом. Для распространенных уровней предоставлены удобные константы: `FRANKENPHP_LOG_LEVEL_DEBUG` (`-4`), `FRANKENPHP_LOG_LEVEL_INFO` (`0`), `FRANKENPHP_LOG_LEVEL_WARN` (`4`) и `FRANKENPHP_LOG_LEVEL_ERROR` (`8`). По умолчанию: `FRANKENPHP_LOG_LEVEL_INFO`.
- **`context`**: Ассоциативный массив дополнительных данных для включения в запись лога.

### Пример

```php
<?php

// Записать простое информационное сообщение
frankenphp_log("Hello from FrankenPHP!");

// Записать предупреждение с контекстными данными
frankenphp_log(
    "Memory usage high",
    FRANKENPHP_LOG_LEVEL_WARN,
    [
        'current_usage' => memory_get_usage(),
        'peak_usage' => memory_get_peak_usage(),
    ],
);

```

При просмотре логов (например, с помощью `docker compose logs`) вывод будет представлен в виде структурированного JSON:

```json
{"level":"info","ts":1704067200,"logger":"frankenphp","msg":"Hello from FrankenPHP!"}
{"level":"warn","ts":1704067200,"logger":"frankenphp","msg":"Memory usage high","current_usage":10485760,"peak_usage":12582912}
```

`frankenphp_log()` также доступна в `frankenphp php-cli`, где она пишет в стандартный поток ошибок.
`php-cli` не загружает `Caddyfile`, поэтому его директивы `log` там не действуют.

## `error_log()`

FrankenPHP также позволяет вести логирование с помощью стандартной функции `error_log()`. Если параметр `$message_type` равен `4` (SAPI),
эти сообщения направляются в логгер Caddy.

По умолчанию сообщения, отправленные через `error_log()`, обрабатываются как неструктурированный текст.
Они полезны для совместимости с существующими приложениями или библиотеками, которые используют стандартную библиотеку PHP.

### Пример с error_log()

```php
error_log("Database connection failed", 4);
```

Это сообщение появится в логах Caddy, часто с префиксом, указывающим, что оно поступило из PHP.

> [!TIP]
> Для лучшей наблюдаемости в продакшене предпочитайте `frankenphp_log()`,
> так как эта функция позволяет фильтровать логи по уровню (Debug, Error и т. д.)
> и выполнять запросы по конкретным полям в вашей инфраструктуре логирования.
