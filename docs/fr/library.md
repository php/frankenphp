---
title: Utiliser FrankenPHP comme bibliothèque Go
description: Embarquez PHP dans n'importe quel programme Go avec la bibliothèque FrankenPHP, servez des scripts PHP via net/http et limitez la portée des workers à des instances de serveur.
---

# Utiliser FrankenPHP comme bibliothèque Go

FrankenPHP n'est pas seulement un module Caddy : il peut être embarqué comme bibliothèque dans n'importe quel programme Go pour exécuter des scripts PHP avec `net/http`.

Les prérequis de compilation sont les mêmes que pour [compiler FrankenPHP depuis les sources](compile.md) : un PHP compilé avec la SAPI embed et ZTS activé, et les options CGO correspondantes.

## Pour commencer

Créez un `Server`, enregistrez-le lors de l'initialisation de FrankenPHP et utilisez-le comme `http.Handler`.

Pour un exemple minimal, consultez [https://pkg.go.dev](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP)

`NewServer()` prend la racine du document, suivie d'options :

- `WithServerName()` : nom lisible utilisé pour attribuer les workers, les métriques et les logs au serveur (par défaut `server_<idx>` lors de l'enregistrement)
- `WithServerSplitPath()` : suffixes de découpage du chemin (par défaut `[".php"]`)
- `WithServerEnv()` : variables d'environnement mises à disposition de chaque requête
- `WithServerLogger()` : `*slog.Logger` à utiliser (par défaut le logger global)

`Init()` démarre le runtime PHP et doit être appelée exactement une fois avant de servir des requêtes ; `Shutdown()` l'arrête. `Validate()` prend les mêmes options et indique si `Init()` les accepterait, sans rien démarrer : un hôte qui remplace une configuration en cours d'exécution devrait l'appeler avant d'arrêter celle en place, car `Init()` ne signale une erreur de déclaration qu'une fois le runtime précédent disparu. Appeler `Server.ServeHTTP()` avant `Init()` ou après `Shutdown()` renvoie `ErrNotRunning`. Le même `*Server` peut être passé à nouveau à `Init()` après un `Shutdown()`, par exemple pour recharger la configuration.

## Serveurs multiples

Plusieurs serveurs peuvent être enregistrés en même temps, chacun avec sa propre racine de document, son environnement et son logger. C'est l'équivalent de plusieurs blocs `php_server` dans un Caddyfile :

```go
// Enregistrer deux serveurs avec des racines de document distinctes
api, _ := frankenphp.NewServer("api/public/")
admin, _ := frankenphp.NewServer("admin/public/")

err := frankenphp.Init(
	frankenphp.WithServer(api),
	frankenphp.WithServer(admin),
)
```

Les requêtes servies via `api.ServeHTTP()` ne voient que la configuration (et, voir ci-dessous, les workers) de ce serveur.

## Workers

Les [scripts worker](worker.md) sont déclarés avec `WithWorkers()`. La portée d'un worker peut être limitée à un serveur avec `WithWorkerServerScope()` : seules les requêtes traitées par cette instance de serveur atteindront le worker. Les requêtes sont associées par chemin de script, ou par un matcher personnalisé enregistré avec `WithWorkerMatcher()` :

```go
// Limiter la portée des workers à un serveur
server, _ := frankenphp.NewServer("public/")

err := frankenphp.Init(
	frankenphp.WithServer(server),
	frankenphp.WithWorkers("app", "public/index.php", 4,
		frankenphp.WithWorkerServerScope(server),
	),
	frankenphp.WithWorkers("api", "public/api.php", 2,
		frankenphp.WithWorkerServerScope(server),
		frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/api/")
		}),
	),
)
```

Les workers déclarés sans portée de serveur sont globaux : ils sont associés par chemin de fichier sur n'importe quel serveur. Comme un worker global n'a pas d'ensemble de requêtes auquel appliquer un matcher, combiner `WithWorkerMatcher()` avec un worker global est une erreur de configuration et `Init()` la rejette.

## Options par requête

`Server.ServeHTTP()` accepte des `RequestOption` pour remplacer la configuration du serveur pour une seule requête, par exemple `WithRequestDocumentRoot()`, `WithRequestSplitPath()`, `WithRequestEnv()` ou `WithRequestLogger()`.

## Compatibilité avec l'API antérieure à Server

La fonction `frankenphp.ServeHTTP()`, définie au niveau du package, continue de fonctionner sans enregistrer de serveur : les requêtes préparées avec `frankenphp.NewRequestWithContext()` sont exécutées sur un serveur interne de repli portant la configuration globale. Le nouveau code devrait privilégier des instances explicites de `Server`.
