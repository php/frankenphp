---
title: Métriques Prometheus de FrankenPHP pour les threads et les workers
description: Liste des métriques compatibles Prometheus exposées par FrankenPHP via Caddy, couvrant les threads PHP, les workers, les temps de requête, la profondeur des files d'attente, les plantages et les redémarrages.
---

# Métriques

> [!TIP]
> Pour une solution d'observabilité complète, incluant des tableaux de bord en temps réel et la surveillance en production, consultez la page [Observabilité](observability.md).

## Export Prometheus

Lorsque les [métriques Caddy](https://caddyserver.com/docs/metrics) sont activées, FrankenPHP expose les métriques suivantes :

- `frankenphp_total_threads`: Le nombre de threads PHP démarrés, y compris ceux ajoutés par la mise à l'échelle automatique.
- `frankenphp_busy_threads`: Le nombre de threads PHP en cours de traitement d'une requête (les workers en cours d'exécution consomment toujours un thread).
- `frankenphp_queue_depth`: Le nombre de requêtes régulières en file d'attente.
- `frankenphp_total_workers{worker="[worker_name]"}`: Le nombre total de workers.
- `frankenphp_busy_workers{worker="[worker_name]"}`: Le nombre de workers qui traitent actuellement une requête.
- `frankenphp_worker_request_time{worker="[worker_name]"}`: Le temps passé à traiter les requêtes par tous les workers.
- `frankenphp_worker_request_count{worker="[worker_name]"}`: Le nombre de requêtes traitées par tous les workers.
- `frankenphp_ready_workers{worker="[worker_name]"}`: Le nombre de workers qui ont appelé `frankenphp_handle_request` au moins une fois.
- `frankenphp_worker_crashes{worker="[worker_name]"}`: Le nombre de fois où un worker s'est arrêté de manière inattendue.
- `frankenphp_worker_restarts{worker="[worker_name]"}`: Le nombre de fois où un worker a été délibérément redémarré.
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: Le nombre de requêtes en file d'attente.
- `frankenphp_opcache_restarts{reason="[reason]"}`: (expérimental) Le nombre de redémarrages de la mémoire partagée d'opcache planifiés, par raison (`oom`, `hash`, `manual`). PHP 8.4 et supérieur.

Pour les métriques de worker, le placeholder `[worker_name]` est remplacé par le nom du worker dans le Caddyfile, sinon le chemin absolu du fichier du worker sera utilisé.

opcache planifie un redémarrage lorsque son cache est plein et que plus de `opcache.max_wasted_percentage` de celui-ci a été gaspillé par des invalidations. Le redémarrage a lieu au début de la requête suivante ; la mise en cache est désactivée jusque-là, et les threads PHP en cours d'exécution peuvent encore référencer l'ancienne mémoire, ce qui peut faire planter le processus. Le compteur doit rester à zéro : augmentez `opcache.memory_consumption`, `opcache.max_accelerated_files` ou `opcache.max_wasted_percentage`. `manual` ne devrait jamais apparaître, FrankenPHP remplace `opcache_reset()`. Chaque redémarrage est également journalisé. Cette métrique sera supprimée lorsqu'opcache gérera les redémarrages de manière sûre sous ZTS.

## Endpoint d'état des threads

FrankenPHP expose un endpoint `/frankenphp/threads` via l'[API d'administration de Caddy](https://caddyserver.com/docs/api).
Il renvoie un instantané JSON de tous les threads PHP actifs, utile pour le débogage et la création d'outils d'observabilité.

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### Format de la réponse

L'endpoint renvoie un objet JSON avec la structure suivante :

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

### Champs

| Champ | Type | Description |
|---|---|---|
| `ReservedThreadCount` | integer | Le nombre de threads réservés à la mise à l'échelle automatique qui ne sont pas encore actifs. |

Chaque entrée de `ThreadDebugStates` contient :

| Champ | Type | Description |
|---|---|---|
| `Index` | integer | L'index du thread. |
| `Name` | string | Le nom du thread (par exemple, le chemin du fichier du worker). |
| `State` | string | L'état interne du thread (par exemple, `ready`, `shutting down`). |
| `IsWaiting` | boolean | Indique si le thread attend une requête. |
| `IsBusy` | boolean | Indique si le thread traite actuellement une requête. |
| `WaitingSinceMilliseconds` | integer | Durée d'inactivité du thread, en millisecondes. `0` si le thread est occupé. |
| `CurrentURI` | string | L'URI en cours de traitement. Vide si le thread est inactif. |
| `CurrentMethod` | string | La méthode HTTP de la requête en cours (par exemple, `GET`, `POST`). Vide si le thread est inactif. |
| `RequestStartedAt` | integer | Timestamp Unix en millisecondes du début de la requête en cours. `0` si le thread est inactif. |
| `RequestCount` | integer | Le nombre total de requêtes traitées par ce thread depuis son démarrage. |
| `MemoryUsage` | integer | L'utilisation mémoire actuelle de PHP pour ce thread, en octets. |
