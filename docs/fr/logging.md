---
title: Journalisation dans FrankenPHP avec frankenphp_log() et Caddy
description: Émettez des logs structurés depuis PHP avec frankenphp_log() ou error_log() dans FrankenPHP, acheminés par le système de journalisation de Caddy en JSON pour Datadog, Loki ou Elastic.
---

# Journalisation

> [!TIP]
> La journalisation est l'un des volets de l'observabilité de FrankenPHP. Consultez la page [Observabilité](observability.md) pour une vue d'ensemble, y compris la surveillance en temps réel et les métriques.

FrankenPHP s'intègre au [système de journalisation de Caddy](https://caddyserver.com/docs/logging).
Vous pouvez journaliser des messages avec les fonctions PHP standards ou utiliser la fonction dédiée `frankenphp_log()` pour bénéficier de
fonctionnalités avancées de journalisation structurée.

## `frankenphp_log()`

La fonction `frankenphp_log()` vous permet d'émettre des logs structurés directement depuis votre application PHP,
ce qui facilite grandement l'ingestion dans des plateformes comme Datadog, Grafana Loki ou Elastic, ainsi que la prise en charge d'OpenTelemetry.

En interne, `frankenphp_log()` encapsule [le package `log/slog` de Go](https://pkg.go.dev/log/slog) pour fournir des fonctionnalités de journalisation
riches.

Ces logs incluent le niveau de sévérité et des données de contexte optionnelles.

```php
function frankenphp_log(string $message, int $level = FRANKENPHP_LOG_LEVEL_INFO, array $context = []): void
```

### Paramètres

- **`message`** : Le message du log.
- **`level`** : Le niveau de sévérité du log. Peut être n'importe quel entier. Des constantes sont fournies pour les niveaux courants : `FRANKENPHP_LOG_LEVEL_DEBUG` (`-4`), `FRANKENPHP_LOG_LEVEL_INFO` (`0`), `FRANKENPHP_LOG_LEVEL_WARN` (`4`) et `FRANKENPHP_LOG_LEVEL_ERROR` (`8`). La valeur par défaut est `FRANKENPHP_LOG_LEVEL_INFO`.
- **`context`** : Un tableau associatif de données supplémentaires à inclure dans l'entrée de log.

### Exemple

```php
<?php

// Journaliser un simple message d'information
frankenphp_log("Hello from FrankenPHP!");

// Journaliser un avertissement avec des données de contexte
frankenphp_log(
    "Memory usage high",
    FRANKENPHP_LOG_LEVEL_WARN,
    [
        'current_usage' => memory_get_usage(),
        'peak_usage' => memory_get_peak_usage(),
    ],
);

```

Lors de la consultation des logs (par exemple, via `docker compose logs`), la sortie apparaîtra sous forme de JSON structuré :

```json
{"level":"info","ts":1704067200,"logger":"frankenphp","msg":"Hello from FrankenPHP!"}
{"level":"warn","ts":1704067200,"logger":"frankenphp","msg":"Memory usage high","current_usage":10485760,"peak_usage":12582912}
```

`frankenphp_log()` est également disponible dans `frankenphp php-cli`, où elle écrit sur la sortie d'erreur standard.
`php-cli` ne charge pas le `Caddyfile`, ses directives `log` ne s'y appliquent donc pas.

## `error_log()`

FrankenPHP permet également de journaliser avec la fonction standard `error_log()`. Si le paramètre `$message_type` vaut `4` (SAPI),
ces messages sont acheminés vers le logger de Caddy.

Par défaut, les messages envoyés via `error_log()` sont traités comme du texte non structuré.
Ils sont utiles pour la compatibilité avec les applications ou bibliothèques existantes qui reposent sur la bibliothèque standard de PHP.

### Exemple avec error_log()

```php
error_log("Database connection failed", 4);
```

Ce message apparaîtra dans les logs de Caddy, souvent préfixé pour indiquer qu'il provient de PHP.

> [!TIP]
> Pour une meilleure observabilité dans les environnements de production, préférez `frankenphp_log()`,
> car elle vous permet de filtrer les logs par niveau (Debug, Error, etc.)
> et d'interroger des champs spécifiques dans votre infrastructure de journalisation.
