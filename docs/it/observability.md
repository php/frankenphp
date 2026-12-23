---
title: Osservabilità di FrankenPHP con metriche, log ed Ember TUI
description: Monitorare FrankenPHP in sviluppo e in produzione con metriche Prometheus, log strutturati, la dashboard TUI di Ember e configurazioni di scraping personalizzate per Grafana.
---

# Osservabilità

FrankenPHP fornisce funzionalità di osservabilità integrate: [metriche compatibili con Prometheus](metrics.md) e [log strutturati](logging.md).
Queste funzionalità, combinate con gli strumenti consigliati di seguito, offrono piena visibilità sul comportamento dell'applicazione PHP in sviluppo e in produzione.

## Ember TUI ed esportatore Prometheus

[Ember](https://github.com/alexandre-daubois/ember) è il modo più semplice per monitorare FrankenPHP.

Si connette all'API di amministrazione di Caddy e si integra a fondo con FrankenPHP, fornendo visibilità in tempo reale senza alcuna configurazione né infrastruttura esterna.

È progettato per essere utilizzato in sviluppo e in produzione, con una dashboard TUI per l'uso locale e una modalità demone di esportazione Prometheus per il monitoraggio in produzione.

> [!TIP]
> Vedere la [documentazione di Ember](https://github.com/alexandre-daubois/ember) per l'elenco completo delle funzionalità e i dettagli di configurazione.

## Metriche

FrankenPHP espone metriche compatibili con Prometheus per thread, worker, elaborazione delle richieste e profondità della coda quando le [metriche Caddy](https://caddyserver.com/docs/metrics) sono abilitate.

Vedere la pagina [Metriche](metrics.md) per l'elenco completo delle metriche disponibili.

## Log

FrankenPHP si integra con il sistema di log di Caddy e fornisce `frankenphp_log()` per log strutturati con livelli di gravità e dati di contesto, semplificando l'acquisizione in piattaforme come Datadog, Grafana Loki o Elastic.

Vedere la pagina [Log](logging.md) per i dettagli di utilizzo.

## Configurazione Prometheus/Grafana personalizzata

Se si preferisce uno stack di monitoraggio personalizzato, è possibile effettuare lo scraping delle metriche di FrankenPHP direttamente.
Ci sono due opzioni:

1. **Scraping diretto di Caddy**: Caddy espone le metriche sul suo endpoint di amministrazione (predefinito: `localhost:2019/metrics`)
2. **Scraping tramite Ember**: quando si esegue Ember con `--expose`, questo espone le metriche di FrankenPHP insieme a metriche calcolate a partire dai dati di Caddy (RPS, percentili di latenza, tassi di errore) su un endpoint dedicato.
