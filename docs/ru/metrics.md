---
title: Метрики Prometheus в FrankenPHP для потоков и воркеров
description: Список совместимых с Prometheus метрик, предоставляемых FrankenPHP через Caddy и охватывающих PHP-потоки, воркеры, время обработки запросов, глубину очереди, сбои и перезапуски.
---

# Метрики

> [!TIP]
> Полное описание настройки наблюдаемости, включая дашборды в реальном времени и мониторинг в продакшене, см. на странице [Наблюдаемость](observability.md).

## Экспорт в Prometheus

При включении [метрик Caddy](https://caddyserver.com/docs/metrics) FrankenPHP предоставляет следующие метрики:

- `frankenphp_total_threads`: Количество запущенных PHP-потоков, включая те, которые добавлены за счет автоматического масштабирования.
- `frankenphp_busy_threads`: Количество потоков PHP, которые в данный момент обрабатывают запрос (работающие воркеры всегда занимают поток).
- `frankenphp_queue_depth`: Количество обычных запросов в очереди.
- `frankenphp_total_workers{worker="[worker_name]"}`: Общее количество воркеров.
- `frankenphp_busy_workers{worker="[worker_name]"}`: Количество воркеров, которые в данный момент обрабатывают запрос.
- `frankenphp_worker_request_time{worker="[worker_name]"}`: Время, затраченное всеми воркерами на обработку запросов.
- `frankenphp_worker_request_count{worker="[worker_name]"}`: Количество запросов, обработанных всеми воркерами.
- `frankenphp_ready_workers{worker="[worker_name]"}`: Количество воркеров, которые вызвали `frankenphp_handle_request` хотя бы один раз.
- `frankenphp_worker_crashes{worker="[worker_name]"}`: Количество случаев неожиданного завершения воркера.
- `frankenphp_worker_restarts{worker="[worker_name]"}`: Количество случаев, когда воркер был перезапущен целенаправленно.
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: Количество запросов в очереди.
- `frankenphp_opcache_restarts{reason="[reason]"}`: (экспериментально) Количество запланированных перезапусков разделяемой памяти opcache по причинам (`oom`, `hash`, `manual`). PHP 8.4 и выше.

Для метрик воркеров плейсхолдер `[worker_name]` заменяется на имя воркера в Caddyfile, а если оно не задано, используется абсолютный путь к файлу воркера.

opcache планирует перезапуск, когда его кэш заполнен и более `opcache.max_wasted_percentage` кэша потеряно из-за инвалидаций. Перезапуск выполняется при начале следующего запроса; до этого момента кэширование отключено, а работающие PHP-потоки могут по-прежнему ссылаться на старую память, что может привести к аварийному завершению процесса. Счетчик должен оставаться равным нулю: увеличьте `opcache.memory_consumption`, `opcache.max_accelerated_files` или `opcache.max_wasted_percentage`. Причина `manual` не должна появляться никогда, так как FrankenPHP переопределяет `opcache_reset()`. Каждый перезапуск также записывается в лог. Эта метрика будет удалена, как только opcache начнет безопасно обрабатывать перезапуски в режиме ZTS.

## Эндпоинт состояния потоков

FrankenPHP предоставляет эндпоинт `/frankenphp/threads` через [API администрирования Caddy](https://caddyserver.com/docs/api).
Он возвращает JSON-снимок всех активных PHP-потоков, полезный для отладки и создания инструментов наблюдаемости.

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### Формат ответа

Эндпоинт возвращает JSON-объект со следующей структурой:

```json
{
    "ThreadDebugStates": [
        {
            "Index": 0,
            "Name": "worker-/path/to/worker.php",
            "State": "ready",
            "IsWaiting": true,
            "IsBusy": false,
            "WaitingSinceMilliseconds": 1234,
            "CurrentURI": "",
            "CurrentMethod": "",
            "RequestStartedAt": 0,
            "RequestCount": 42,
            "MemoryUsage": 2097152
        }
    ],
    "ReservedThreadCount": 3
}
```

### Поля

| Поле | Тип | Описание |
|---|---|---|
| `ReservedThreadCount` | integer | Количество потоков, зарезервированных для автоматического масштабирования, которые еще не активны. |

Каждый элемент `ThreadDebugStates` содержит:

| Поле | Тип | Описание |
|---|---|---|
| `Index` | integer | Индекс потока. |
| `Name` | string | Имя потока (например, путь к файлу воркера). |
| `State` | string | Внутреннее состояние потока (например, `ready`, `shutting down`). |
| `IsWaiting` | boolean | Ожидает ли поток запрос. |
| `IsBusy` | boolean | Обрабатывает ли поток запрос в данный момент. |
| `WaitingSinceMilliseconds` | integer | Как долго поток простаивает, в миллисекундах. `0`, если поток занят. |
| `CurrentURI` | string | Обрабатываемый в данный момент URI. Пусто, если поток простаивает. |
| `CurrentMethod` | string | HTTP-метод текущего запроса (например, `GET`, `POST`). Пусто, если поток простаивает. |
| `RequestStartedAt` | integer | Временная метка Unix в миллисекундах, соответствующая началу текущего запроса. `0`, если поток простаивает. |
| `RequestCount` | integer | Общее количество запросов, обработанных этим потоком с момента запуска. |
| `MemoryUsage` | integer | Текущее потребление памяти PHP потоком, в байтах. |
