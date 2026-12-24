---
title: Metriche Prometheus di FrankenPHP per thread e worker
description: Elenco delle metriche compatibili con Prometheus esposte da FrankenPHP tramite Caddy, relative a thread PHP, worker, tempi delle richieste, profondità della coda, crash e riavvii.
---

# Metriche

> [!TIP]
> Per una configurazione completa dell'osservabilità, compresi dashboard in tempo reale e monitoraggio della produzione, consultare la pagina [Osservabilità](observability.md).

## Esportazione Prometheus

Quando le [metriche Caddy](https://caddyserver.com/docs/metrics) sono abilitate, FrankenPHP espone le seguenti metriche:

- `frankenphp_total_threads`: Il numero di thread PHP avviati, compresi quelli aggiunti dal ridimensionamento automatico.
- `frankenphp_busy_threads`: Il numero di thread PHP che attualmente elaborano una richiesta (i worker in esecuzione consumano sempre un thread).
- `frankenphp_queue_depth`: Il numero di richieste regolari in coda.
- `frankenphp_total_workers{worker="[worker_name]"}`: Il numero totale di worker.
- `frankenphp_busy_workers{worker="[worker_name]"}`: Il numero di worker che attualmente elaborano una richiesta.
- `frankenphp_worker_request_time{worker="[worker_name]"}`: Il tempo impiegato per elaborare le richieste da tutti i worker.
- `frankenphp_worker_request_count{worker="[worker_name]"}`: Il numero di richieste elaborate da tutti i worker.
- `frankenphp_ready_workers{worker="[worker_name]"}`: Il numero di worker che hanno chiamato `frankenphp_handle_request` almeno una volta.
- `frankenphp_worker_crashes{worker="[worker_name]"}`: Il numero di volte in cui un worker è terminato in modo imprevisto.
- `frankenphp_worker_restarts{worker="[worker_name]"}`: Il numero di volte in cui un worker è stato riavviato deliberatamente.
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: Il numero di richieste in coda.
- `frankenphp_opcache_restarts{reason="[reason]"}`: (sperimentale) Il numero di riavvii pianificati della memoria condivisa di opcache, in base al motivo (`oom`, `hash`, `manual`). PHP 8.4 e successivi.

Per le metriche dei worker, il segnaposto `[worker_name]` viene sostituito dal nome del worker nel Caddyfile, altrimenti verrà utilizzato il percorso assoluto del file del worker.

opcache pianifica un riavvio quando la sua cache è piena e più di `opcache.max_wasted_percentage` di essa è stato sprecato dalle invalidazioni. Il riavvio viene eseguito all'inizio della richiesta successiva; fino ad allora la cache è disattivata e i thread PHP in esecuzione potrebbero ancora fare riferimento alla vecchia memoria, il che può causare il crash del processo. Il contatore dovrebbe restare a zero: aumentare `opcache.memory_consumption`, `opcache.max_accelerated_files` o `opcache.max_wasted_percentage`. `manual` non dovrebbe mai comparire, FrankenPHP sovrascrive `opcache_reset()`. Ogni riavvio viene anche registrato nei log. Questa metrica verrà rimossa non appena opcache gestirà i riavvii in modo sicuro con ZTS.

## Endpoint dello stato dei thread

FrankenPHP espone un endpoint `/frankenphp/threads` tramite l'[API di amministrazione Caddy](https://caddyserver.com/docs/api).
Restituisce un'istantanea JSON di tutti i thread PHP attivi, utile per il debug e per la creazione di strumenti di osservabilità.

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### Formato della risposta

L'endpoint restituisce un oggetto JSON con la seguente struttura:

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

### Campi

| Campo | Tipo | Descrizione |
|---|---|---|
| `ReservedThreadCount` | integer | Il numero di thread riservati per il ridimensionamento automatico che non sono ancora attivi. |

Ogni voce in `ThreadDebugStates` contiene:

| Campo | Tipo | Descrizione |
|---|---|---|
| `Index` | integer | L'indice del thread. |
| `Name` | string | Il nome del thread (ad es. il percorso del file del worker). |
| `State` | string | Lo stato interno del thread (ad es. `ready`, `shutting down`). |
| `IsWaiting` | boolean | Indica se il thread è in attesa di una richiesta. |
| `IsBusy` | boolean | Indica se il thread sta attualmente elaborando una richiesta. |
| `WaitingSinceMilliseconds` | integer | Da quanto tempo il thread è inattivo, in millisecondi. `0` se il thread è occupato. |
| `CurrentURI` | string | L'URI attualmente in elaborazione. Vuoto se il thread è inattivo. |
| `CurrentMethod` | string | Il metodo HTTP della richiesta corrente (ad es. `GET`, `POST`). Vuoto se il thread è inattivo. |
| `RequestStartedAt` | integer | Timestamp Unix in millisecondi di quando è iniziata la richiesta corrente. `0` se il thread è inattivo. |
| `RequestCount` | integer | Il numero totale di richieste elaborate da questo thread dal suo avvio. |
| `MemoryUsage` | integer | L'utilizzo corrente di memoria PHP del thread, in byte. |
