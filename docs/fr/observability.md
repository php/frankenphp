---
title: Observabilité de FrankenPHP avec les métriques, les logs et Ember TUI
description: Surveillez FrankenPHP en développement et en production grâce aux métriques Prometheus, aux logs structurés, au tableau de bord Ember TUI et à des configurations de collecte Grafana personnalisées.
---

# Observabilité

FrankenPHP fournit des fonctionnalités d'observabilité intégrées : des [métriques compatibles Prometheus](metrics.md) et une [journalisation structurée](logging.md).
Ces fonctionnalités, combinées aux outils recommandés ci-dessous, vous donnent une visibilité complète sur le comportement de votre application PHP en développement et en production.

## Ember TUI et exportateur Prometheus

[Ember](https://github.com/alexandre-daubois/ember) est le moyen le plus convivial de surveiller FrankenPHP.

Il se connecte à l'API d'administration de Caddy et s'intègre étroitement à FrankenPHP, offrant une visibilité en temps réel sans configuration ni infrastructure externe.

Il est conçu pour être utilisé en développement et en production, avec un tableau de bord TUI pour un usage local et un mode démon d'export Prometheus pour la surveillance en production.

> [!TIP]
> Consultez la [documentation d'Ember](https://github.com/alexandre-daubois/ember) pour la liste complète des fonctionnalités et les détails d'installation.

## Métriques

FrankenPHP expose des métriques compatibles Prometheus pour les threads, les workers, le traitement des requêtes et la profondeur des files d'attente lorsque les [métriques Caddy](https://caddyserver.com/docs/metrics) sont activées.

Consultez la page [Métriques](metrics.md) pour la liste complète des métriques disponibles.

## Journalisation

FrankenPHP s'intègre au système de journalisation de Caddy et fournit `frankenphp_log()` pour une journalisation structurée avec des niveaux de sévérité et des données de contexte, ce qui simplifie l'ingestion dans des plateformes comme Datadog, Grafana Loki ou Elastic.

Consultez la page [Journalisation](logging.md) pour les détails d'utilisation.

## Configuration Prometheus/Grafana personnalisée

Si vous préférez une pile de surveillance personnalisée, vous pouvez collecter directement les métriques de FrankenPHP.
Il existe deux options :

1. **Collecter directement depuis Caddy** : Caddy expose les métriques sur son endpoint d'administration (par défaut : `localhost:2019/metrics`)
2. **Collecter via Ember** : lorsqu'Ember est exécuté avec `--expose`, il expose les métriques de FrankenPHP ainsi que des métriques calculées à partir des données de Caddy (RPS, percentiles de latence, taux d'erreur) sur un endpoint dédié.
