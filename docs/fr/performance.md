---
title: Guide d'optimisation des performances de FrankenPHP
description: Optimisez FrankenPHP pour un débit plus élevé et une latence plus faible : nombre de threads, mode worker, glibc vs musl, runtime Go, OPcache et options du Caddyfile.
---

# Performance

Par défaut, FrankenPHP essaie d'offrir un bon compromis entre performance et facilité d'utilisation.
Cependant, il est possible d'améliorer considérablement les performances
