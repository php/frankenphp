---
title: "Workers d'extension FrankenPHP : pools de threads PHP en arrière-plan"
description: Utilisez les workers d'extension FrankenPHP pour gérer un pool de threads PHP dédié depuis une extension Go pour les files d'attente, planificateurs, écouteurs d'événements et protocoles personnalisés.
---

# Workers d'extension

Les Workers d'extension permettent à votre [extension FrankenPHP](https://frankenphp.dev/docs/extensions/) de gérer un pool dédié de threads PHP pour exécuter des tâches en arrière-plan, gérer des événements asynchrones ou implémenter des protocoles personnalisés. Cela se révèle utile pour les systèmes de files d'attente, les event listeners, les planificateurs, etc.

## Enregistrement du worker

### Enregistrement statique

Si vous n'avez pas besoin de rendre le worker configurable par l'utilisateur (chemin de script fixe, nombre de threads fixe), vous pouvez simplement enregistrer le worker dans la fonction `init()`.

```go
// Enregistrement statique d'un worker d'extension FrankenPHP
package myextension

import (
	"github.com/dunglas/frankenphp"
	"github.com/dunglas/frankenphp/caddy"
)

// Handle global pour communiquer avec le pool de workers
var worker frankenphp.Workers

func init() {
	// Enregistre le worker lorsque le module est chargé.
	worker = caddy.RegisterWorkers(
		"my-internal-worker", // Nom unique
		"worker.php",         // Chemin du script (relatif à l'exécution ou absolu)
		2,                    // Nombre de threads fixe
		// Hooks de cycle de vie optionnels
		frankenphp.WithWorkerOnServerStartup(func() {
			// Logique de configuration globale...
		}),
	)
}
```

### Dans un module Caddy (configurable par l'utilisateur)

Si vous prévoyez de partager votre extension (comme une file d'attente générique ou un écouteur d'événements), vous devriez l'envelopper dans un module Caddy. Cela permet aux utilisateurs de configurer le chemin du script et le nombre de threads via leur `Caddyfile`. Cela nécessite d'implémenter l'interface `caddy.Provisioner` et de parser le Caddyfile ([voir l'exemple du module Caddy frankenphp-queue](https://github.com/dunglas/frankenphp-queue/blob/main/caddy.go)).

### Dans une application Go pure (intégration)

Si vous [intégrez FrankenPHP dans une application Go standard sans Caddy](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP), vous pouvez enregistrer des workers d'extension en utilisant `frankenphp.WithExtensionWorkers` lors de l'initialisation des options.

## Interaction avec les workers

Une fois le pool de workers actif, vous pouvez lui envoyer des tâches. Cela peut être fait à l'intérieur de [fonctions natives exportées vers PHP](https://frankenphp.dev/docs/extensions/#écrire-lextension), ou à partir de toute logique Go telle qu'un planificateur cron, un écouteur d'événements (MQTT, Kafka), ou toute autre goroutine.

### Mode sans tête : `SendMessage`

Utilisez `SendMessage` pour passer des données brutes directement à votre script worker. C'est idéal pour les files d'attente ou les commandes simples.

#### Exemple : une extension de file d'attente asynchrone

```go
// Extension FrankenPHP : envoyer des messages bruts à un worker via SendMessage
// #include <Zend/zend_types.h>
import "C"
import (
	"context"
	"unsafe"
	"github.com/dunglas/frankenphp"
)

//export_php:function my_queue_push(mixed $data): bool
func my_queue_push(data *C.zval) bool {
	// 1. S'assurer que le worker est prêt
	if worker == nil {
		return false
	}

	// 2. Envoyer au worker en arrière-plan
	_, err := worker.SendMessage(
		context.Background(), // Contexte Go standard
		unsafe.Pointer(data), // Données à passer au worker
		nil, // http.ResponseWriter optionnel
	)

	return err == nil
}
```

Une `zval` appartient au thread PHP qui l'a créée. `SendMessage` la convertit donc avec `GoValue()` et le worker reçoit sa propre valeur.
L'originale reste la propriété de l'appelant. Les listes sont réindexées et les autres tableaux reçoivent des clés de type chaîne.
Les types qui ne peuvent pas être convertis, comme les objets, font que `SendMessage` renvoie une erreur.

### Émulation HTTP : `SendRequest`

Utilisez `SendRequest` si votre extension doit invoquer un script PHP qui s'attend à un environnement web standard (remplir `$_SERVER`, `$_GET`, etc.).

```go
// Extension FrankenPHP : invoquer un script PHP worker via SendRequest (émulation HTTP)
// #include <Zend/zend_types.h>
import "C"
import (
	"net/http"
	"net/http/httptest"
	"unsafe"
	"github.com/dunglas/frankenphp"
)

//export_php:function my_worker_http_request(string $path): string
func my_worker_http_request(path *C.zend_string) unsafe.Pointer {
	// 1. Préparer la requête et l'enregistreur
	url := frankenphp.GoString(unsafe.Pointer(path))
	req, _ := http.NewRequest("GET", url, http.NoBody)
	rr := httptest.NewRecorder()

	// 2. Envoyer au worker
	if err := worker.SendRequest(rr, req); err != nil {
		return nil
	}

	// 3. Retourner la réponse capturée
	return frankenphp.PHPString(rr.Body.String(), false)
}
```

## Script worker

Le script worker PHP s'exécute dans une boucle et peut gérer à la fois les messages bruts et les requêtes HTTP.

```php
<?php
// Script worker d'extension FrankenPHP : gère les messages bruts et les requêtes HTTP
$handler = function ($payload = null) {
    // Cas 1 : Mode Message
    if ($payload !== null) {
        return "Received payload: " . $payload;
    }

    // Cas 2 : Mode HTTP (les superglobales PHP standards sont peuplées)
    echo "Hello from page: " . $_SERVER['REQUEST_URI'];
};

while (frankenphp_handle_request($handler)) {
    gc_collect_cycles();
}
```

## Hooks de cycle de vie

FrankenPHP fournit des hooks pour exécuter du code Go à des points spécifiques du cycle de vie.

| Type de hook | Nom de l'option              | Signature            | Contexte et cas d'utilisation                                                         |
| :----------- | :--------------------------- | :------------------- | :------------------------------------------------------------------------------------ |
| **Serveur**  | `WithWorkerOnServerStartup`  | `func()`             | Configuration globale. Exécuté **Une fois**. Exemple : Connexion à NATS/Redis.        |
| **Serveur**  | `WithWorkerOnServerShutdown` | `func()`             | Nettoyage global. Exécuté **Une fois**. Exemple : Fermeture des connexions partagées. |
| **Thread**   | `WithWorkerOnReady`          | `func(threadID int)` | Configuration par thread. Appelé lorsqu'un thread démarre. Reçoit l'ID du Thread.     |
| **Thread**   | `WithWorkerOnShutdown`       | `func(threadID int)` | Nettoyage par thread. Reçoit l'ID du Thread.                                          |

### Exemple

```go
// Worker d'extension FrankenPHP avec des hooks de cycle de vie
package myextension

import (
    "fmt"
    "github.com/dunglas/frankenphp"
    frankenphpCaddy "github.com/dunglas/frankenphp/caddy"
)

func init() {
    workerHandle = frankenphpCaddy.RegisterWorkers(
        "my-worker", "worker.php", 2,

        // Démarrage du Serveur (Global)
        frankenphp.WithWorkerOnServerStartup(func() {
            fmt.Println("Extension: Server starting up...")
        }),

        // Thread Prêt (Par Thread)
        // Note : La fonction accepte un entier représentant l'ID du Thread
        frankenphp.WithWorkerOnReady(func(id int) {
            fmt.Printf("Extension: Worker thread #%d is ready.\n", id)
        }),
    )
}
```
