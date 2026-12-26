---
title: Métricas Prometheus de FrankenPHP para hilos y workers
description: Lista de métricas compatibles con Prometheus expuestas por FrankenPHP a través de Caddy, que cubren hilos PHP, workers, tiempos de solicitud, profundidad de la cola, fallos y reinicios.
---

# Métricas

> [!TIP]
> Para una configuración de observabilidad completa que incluye paneles en tiempo real y monitoreo en producción, consulta la página [Observabilidad](observability.md).

## Exportación a Prometheus

Cuando las [métricas de Caddy](https://caddyserver.com/docs/metrics) están habilitadas, FrankenPHP expone las siguientes métricas:

- `frankenphp_total_threads`: El número de hilos PHP iniciados, incluidos los añadidos por el autoescalado.
- `frankenphp_busy_threads`: El número de hilos PHP procesando actualmente una solicitud (los workers en ejecución siempre consumen un hilo).
- `frankenphp_queue_depth`: El número de solicitudes regulares en cola.
- `frankenphp_total_workers{worker="[worker_name]"}`: El número total de workers.
- `frankenphp_busy_workers{worker="[worker_name]"}`: El número de workers procesando actualmente una solicitud.
- `frankenphp_worker_request_time{worker="[worker_name]"}`: El tiempo dedicado al procesamiento de solicitudes por todos los workers.
- `frankenphp_worker_request_count{worker="[worker_name]"}`: El número de solicitudes procesadas por todos los workers.
- `frankenphp_ready_workers{worker="[worker_name]"}`: El número de workers que han llamado a `frankenphp_handle_request` al menos una vez.
- `frankenphp_worker_crashes{worker="[worker_name]"}`: El número de veces que un worker ha terminado inesperadamente.
- `frankenphp_worker_restarts{worker="[worker_name]"}`: El número de veces que un worker ha sido reiniciado deliberadamente.
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: El número de solicitudes en cola.
- `frankenphp_opcache_restarts{reason="[reason]"}`: (experimental) El número de reinicios programados de la memoria compartida de opcache, por motivo (`oom`, `hash`, `manual`). PHP 8.4 y versiones posteriores.

Para las métricas de los workers, el marcador de posición `[worker_name]` es reemplazado por el nombre del worker en el Caddyfile; de lo contrario, se usará la ruta absoluta del archivo del worker.

opcache programa un reinicio cuando su caché está llena y las invalidaciones han desperdiciado más de `opcache.max_wasted_percentage` de ella. El reinicio se ejecuta al inicio de la siguiente solicitud; hasta entonces el almacenamiento en caché está desactivado, y los hilos PHP en ejecución pueden seguir haciendo referencia a la memoria antigua, lo que puede provocar la caída del proceso. El contador debería permanecer en cero: aumenta `opcache.memory_consumption`, `opcache.max_accelerated_files` o `opcache.max_wasted_percentage`. `manual` nunca debería aparecer, ya que FrankenPHP reemplaza `opcache_reset()`. Cada reinicio también se registra en los logs. Esta métrica se eliminará cuando opcache gestione los reinicios de forma segura con ZTS.

## Endpoint de estado de los hilos

FrankenPHP expone un endpoint `/frankenphp/threads` a través de la [API de administración de Caddy](https://caddyserver.com/docs/api).
Devuelve una instantánea en JSON de todos los hilos PHP activos, útil para depurar y crear herramientas de observabilidad.

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### Formato de la respuesta

El endpoint devuelve un objeto JSON con la siguiente estructura:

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

### Campos

| Campo | Tipo | Descripción |
|---|---|---|
| `ReservedThreadCount` | integer | El número de hilos reservados para el autoescalado que aún no están activos. |

Cada entrada de `ThreadDebugStates` contiene:

| Campo | Tipo | Descripción |
|---|---|---|
| `Index` | integer | El índice del hilo. |
| `Name` | string | El nombre del hilo (por ejemplo, la ruta del archivo del worker). |
| `State` | string | El estado interno del hilo (por ejemplo, `ready`, `shutting down`). |
| `IsWaiting` | boolean | Si el hilo está esperando una solicitud. |
| `IsBusy` | boolean | Si el hilo está procesando actualmente una solicitud. |
| `WaitingSinceMilliseconds` | integer | Cuánto tiempo lleva inactivo el hilo, en milisegundos. `0` si el hilo está ocupado. |
| `CurrentURI` | string | La URI que se está procesando actualmente. Vacía si el hilo está inactivo. |
| `CurrentMethod` | string | El método HTTP de la solicitud actual (por ejemplo, `GET`, `POST`). Vacío si el hilo está inactivo. |
| `RequestStartedAt` | integer | Marca de tiempo Unix en milisegundos del inicio de la solicitud actual. `0` si el hilo está inactivo. |
| `RequestCount` | integer | El número total de solicitudes que este hilo ha procesado desde que se inició. |
| `MemoryUsage` | integer | El uso actual de memoria de PHP del hilo, en bytes. |
