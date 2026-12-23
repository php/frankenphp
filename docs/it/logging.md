---
title: Log di FrankenPHP con frankenphp_log() e Caddy
description: Emettere log strutturati da PHP con frankenphp_log() o error_log() in FrankenPHP, instradati tramite il sistema di log di Caddy come JSON per Datadog, Loki o Elastic.
---

# Log

> [!TIP]
> I log sono una parte dell'osservabilità di FrankenPHP. Vedere la pagina [Osservabilità](observability.md) per il quadro completo, inclusi il monitoraggio in tempo reale e le metriche.

FrankenPHP si integra perfettamente con il [sistema di log di Caddy](https://caddyserver.com/docs/logging).
È possibile registrare messaggi con le funzioni PHP standard o utilizzare la funzione dedicata `frankenphp_log()` per funzionalità avanzate
di log strutturati.

## `frankenphp_log()`

La funzione `frankenphp_log()` consente di emettere log strutturati direttamente dall'applicazione PHP,
semplificando notevolmente l'acquisizione in piattaforme come Datadog, Grafana Loki o Elastic, così come il supporto di OpenTelemetry.

Internamente, `frankenphp_log()` si basa sul [pacchetto `log/slog` di Go](https://pkg.go.dev/log/slog) per fornire funzionalità di log
avanzate.

Questi log includono il livello di gravità e dati di contesto facoltativi.

```php
function frankenphp_log(string $message, int $level = FRANKENPHP_LOG_LEVEL_INFO, array $context = []): void
```

### Parametri

- **`message`**: la stringa del messaggio di log.
- **`level`**: il livello di gravità del log. Può essere un numero intero arbitrario. Sono fornite costanti di comodo per i livelli comuni: `FRANKENPHP_LOG_LEVEL_DEBUG` (`-4`), `FRANKENPHP_LOG_LEVEL_INFO` (`0`), `FRANKENPHP_LOG_LEVEL_WARN` (`4`) e `FRANKENPHP_LOG_LEVEL_ERROR` (`8`). Il valore predefinito è `FRANKENPHP_LOG_LEVEL_INFO`.
- **`context`**: un array associativo di dati aggiuntivi da includere nella voce di log.

### Esempio

```php
<?php

// Registra un semplice messaggio informativo
frankenphp_log("Hello from FrankenPHP!");

// Registra un avviso con dati di contesto
frankenphp_log(
    "Memory usage high",
    FRANKENPHP_LOG_LEVEL_WARN,
    [
        'current_usage' => memory_get_usage(),
        'peak_usage' => memory_get_peak_usage(),
    ],
);

```

Quando si visualizzano i log (ad es. tramite `docker compose logs`), l'output apparirà come JSON strutturato:

```json
{"level":"info","ts":1704067200,"logger":"frankenphp","msg":"Hello from FrankenPHP!"}
{"level":"warn","ts":1704067200,"logger":"frankenphp","msg":"Memory usage high","current_usage":10485760,"peak_usage":12582912}
```

`frankenphp_log()` è disponibile anche in `frankenphp php-cli`, dove scrive sullo standard error.
`php-cli` non carica il `Caddyfile`, quindi le sue direttive `log` non si applicano in quel contesto.

## `error_log()`

FrankenPHP consente anche di registrare log con la funzione standard `error_log()`. Se il parametro `$message_type` è `4` (SAPI),
questi messaggi vengono instradati al logger di Caddy.

Per impostazione predefinita, i messaggi inviati tramite `error_log()` sono trattati come testo non strutturato.
Sono utili per la compatibilità con applicazioni o librerie esistenti che si basano sulla libreria standard di PHP.

### Esempio con error_log()

```php
error_log("Database connection failed", 4);
```

Questo apparirà nei log di Caddy, spesso con un prefisso che indica l'origine da PHP.

> [!TIP]
> Per una migliore osservabilità negli ambienti di produzione, preferire `frankenphp_log()`,
> poiché consente di filtrare i log per livello (Debug, Error, ecc.)
> e di interrogare campi specifici nella propria infrastruttura di log.
