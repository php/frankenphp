---
title: Guida all'ottimizzazione delle prestazioni di FrankenPHP
description: Ottimizza FrankenPHP per un throughput maggiore e una latenza inferiore: numero di thread, modalità worker, glibc vs musl, runtime di Go, OPcache e opzioni del Caddyfile.
---

# Prestazioni

Per impostazione predefinita, FrankenPHP cerca di offrire un buon compromesso tra prestazioni e facilità d'uso.
Tuttavia, è possibile migliorare sostanzialmente le prestazioni utilizzando una configurazione appropriata.

## Ottimizzazione dei thread e dei worker di FrankenPHP

Per impostazione predefinita, FrankenPHP avvia un numero di thread e worker (in modalità worker) pari a 2 volte il numero disponibile di core della CPU.

I valori appropriati dipendono fortemente da come è scritta l'applicazione, da cosa fa e dall'hardware.
Consigliamo vivamente di modificare questi valori. Per la migliore stabilità del sistema, si consiglia di avere `max_threads` x `memory_limit` < `available_memory`, poiché `max_threads` limita ogni thread eseguito dal processo.

Per trovare i valori corretti, è meglio eseguire test di carico simulando il traffico reale.
[k6](https://k6.io) e [Gatling](https://gatling.io) sono ottimi strumenti per questo.

Per configurare il numero di thread, utilizzare l'opzione `num_threads` della direttiva globale `frankenphp`.

Per modificare il numero
