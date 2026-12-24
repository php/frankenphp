---
title: "Fonctionnement interne de FrankenPHP : threads, machine à états et CGO"
description: "Comment FrankenPHP fonctionne en interne : pool de threads PHP ZTS, machine à états Go, frontière CGO avec la SAPI PHP, mise à l'échelle automatique et sandboxing de l'environnement par thread."
---

# Fonctionnement interne

Ce document explique l'architecture interne de FrankenPHP, en se concentrant sur la gestion des threads, la machine à états et la frontière CGO entre Go et C/PHP.

## Vue d'ensemble de l'architecture de FrankenPHP

FrankenPHP embarque l'interpréteur PHP directement dans Go via CGO. Chaque exécution PHP tourne sur un véritable thread POSIX (et non une goroutine), car le modèle ZTS (Zend Thread Safety) de PHP l'exige. Go orchestre ces threads via une machine à états, tandis que C gère le cycle de vie de la SAPI PHP.

Les principales couches sont :

1. **Couche Go** (fichiers `*.go` à la racine, comme `frankenphp.go`, `phpthread.go`, `thread*.go`, `scaling.go`) : gestion du pool de threads, routage des requêtes, mise à l'échelle automatique
2. **Couche C** (`frankenphp.c`, `frankenphp.h`) : implémentation de la SAPI PHP, boucle d'exécution des scripts, gestion des superglobales
3. **Machine à états** (`internal/state/`) : synchronisation entre les goroutines Go et les threads C

## Types de threads de FrankenPHP

### Thread principal (`phpmainthread.go`)

Le thread PHP principal (`phpMainThread`) initialise le runtime PHP :

1. Il applique les surcharges de `php.ini`
2. Il prend un instantané de l'environnement (`main_thread_env`) pour le sandboxing
3. Il démarre le module SAPI de PHP
4. Il signale au côté Go qu'il est prêt

Il reste actif pendant toute la durée de vie du serveur. Tous les autres threads sont démarrés après qu'il a signalé `Ready`.

### Threads classiques (`threadregular.go`)

Ils gèrent les scripts PHP classiques, à raison d'une requête par invocation. Pour chaque requête :

1. Le thread reçoit une requête via `requestChan` ou le canal partagé `regularRequestChan`
2. Il renvoie le nom de fichier du script depuis `beforeScriptExecution()`
3. La couche C exécute le script PHP
4. `afterScriptExecution()` ferme le contexte de la requête

### Threads worker (`threadworker.go`)

Ils gardent un script PHP actif pendant plusieurs requêtes. Le script PHP appelle `frankenphp_handle_request()` dans une boucle :

1. `beforeScriptExecution()` renvoie le nom de fichier du script worker
2. La couche C commence à exécuter le script PHP
3. Le script PHP appelle `frankenphp_handle_request()`, qui appelle `waitForWorkerRequest()` côté Go
4. Go bloque jusqu'à l'arrivée d'une requête, puis met en place le contexte de la requête
5. La fonction de rappel PHP traite la requête
6. `go_frankenphp_finish_worker_request()` nettoie le contexte de la requête
7. Le script PHP reprend la boucle à l'étape 3

Une fois le script terminé, le worker est redémarré immédiatement s'il avait atteint `frankenphp_handle_request()` au moins une fois (que la sortie ait été propre ou due à une erreur fatale). Le backoff exponentiel n'est appliqué qu'aux échecs de démarrage consécutifs, lorsque le script se termine avant même d'avoir atteint `frankenphp_handle_request()`.

## Machine à états des threads de FrankenPHP

Chaque thread possède un `ThreadState` (défini dans `internal/state/state.go`) qui régit son cycle de vie. La machine à états utilise un `sync.RWMutex` pour toutes les transitions d'état et un modèle d'abonnement basé sur des canaux pour les attentes bloquantes.

### États des threads de FrankenPHP

```text
Lifecycle:        Reserved → BootRequested → Booting → Inactive → Ready ⇄ (processing)
                                                                    ↓
Shutdown:                                                     ShuttingDown → Done → Reserved
                                                                    ↑
Restart (admin/watcher):                                      Restarting → Yielding → Ready
                                                                    ↑
ZTS reboot (max_requests):                                    Rebooting → RebootReady → Ready
                                                                    ↑
Handler transition:                                       TransitionRequested → TransitionInProgress → TransitionComplete
```

L'ensemble complet des états est défini dans `internal/state/state.go` :

| État                   | Description                                                                                                       |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `Reserved`             | Emplacement de thread alloué mais non démarré. Peut être démarré à la demande.                                    |
| `BootRequested`        | Le démarrage a été mis en file d'attente (par exemple, par le thread principal), mais le thread POSIX n'a pas démarré. |
| `Booting`              | Le thread POSIX sous-jacent est en cours de démarrage.                                                            |
| `Inactive`             | Le thread est actif mais aucun handler ne lui est assigné. Empreinte mémoire minimale.                            |
| `Ready`                | Le thread a un handler et est prêt à accepter du travail.                                                         |
| `ShuttingDown`         | Le thread est en cours d'arrêt.                                                                                   |
| `Done`                 | Le thread est complètement arrêté. Il repasse à `Reserved` pour une éventuelle réutilisation.                     |
| `Restarting`           | Le thread worker est en cours de redémarrage (par exemple, via l'API d'administration ou la surveillance de fichiers). |
| `Yielding`             | Le thread worker a cédé le contrôle et attend d'être réactivé.                                                    |
| `Rebooting`            | Le thread worker quitte la boucle C pour un redémarrage ZTS complet (par exemple, `max_requests`).                |
| `RebootReady`          | Le thread C s'est terminé et l'état ZTS est nettoyé, prêt à lancer un nouveau thread C.                           |
| `TransitionRequested`  | Un changement de handler a été demandé depuis le côté Go.                                                         |
| `TransitionInProgress` | Le thread C a pris en compte la demande de transition.                                                            |
| `TransitionComplete`   | Le côté Go a installé le nouveau handler.                                                                         |

### Opérations clés de la machine à états

**`RequestSafeStateChange(nextState)`** : Le principal moyen pour les goroutines externes de demander des changements d'état. Cette opération :

- Réussit de manière atomique depuis `Ready` ou `Inactive` (sous mutex)
- Renvoie `false` immédiatement depuis `ShuttingDown`, `Done` ou `Reserved`
- Bloque et réessaie depuis tout autre état, en attendant `Ready`, `Inactive` ou `ShuttingDown`

Cela garantit l'exclusion mutuelle : un seul des appels à `shutdown()`, `setHandler()` ou `drainWorkerThreads()` peut réussir à la fois sur un thread donné.

**`WaitFor(states...)`** : Bloque jusqu'à ce que le thread atteigne l'un des états spécifiés. Utilise un modèle d'abonnement basé sur des canaux afin que les appelants en attente soient notifiés efficacement.

**`Set(nextState)`** : Changement d'état inconditionnel. Utilisé par le thread lui-même (depuis les callbacks C) pour signaler les transitions d'état.

**`CompareAndSwap(compareTo, swapTo)`** : Comparaison et échange atomiques. Utilisé pour l'initialisation du démarrage.

### Protocole de transition de handler

Lorsqu'un thread doit changer de handler (par exemple, d'inactif à worker) :

```text
Go side (setHandler)           C side (PHP thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  TransitionRequested)
close(drainChan)
                               detects drain
                               Set(TransitionInProgress)
WaitFor(TransitionInProgress)
  → unblocked                  WaitFor(TransitionComplete)
handler = newHandler
drainChan = make(chan struct{})
Set(TransitionComplete)
                                 → unblocked
                               newHandler.beforeScriptExecution()
```

Ce protocole garantit que le pointeur du handler n'est jamais lu et écrit simultanément.

### Protocole de redémarrage des workers

Lorsque les workers sont redémarrés (par exemple, via l'API d'administration) :

```text
Go side (RestartWorkers)       C side (worker thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  Restarting)
close(drainChan)
                               detects drain in waitForWorkerRequest()
                               returns false → PHP script exits
                               beforeScriptExecution():
                                 state is Restarting →
                                 Set(Yielding)
WaitFor(Yielding)
  → unblocked                    WaitFor(Ready, ShuttingDown)
drainChan = make(chan struct{})
Set(Ready)
                                 → unblocked
                               beforeScriptExecution() recurse:
                                 state is Ready → normal execution
```

## Frontière CGO entre Go et PHP

### Fonctions Go exportées

Le code C appelle des fonctions Go via les exports CGO. Les principaux callbacks sont :

| Fonction                                    | Appelée quand                                                    |
| ------------------------------------------- | ---------------------------------------------------------------- |
| `go_frankenphp_before_script_execution`     | La boucle C a besoin du prochain script à exécuter               |
| `go_frankenphp_after_script_execution`      | Le script PHP a fini de s'exécuter                               |
| `go_frankenphp_worker_handle_request_start` | La fonction `frankenphp_handle_request()` du worker est appelée  |
| `go_frankenphp_finish_worker_request`       | Le gestionnaire de requêtes du worker a rendu la main            |
| `go_ub_write`                               | PHP produit une sortie (`echo`, etc.)                            |
| `go_read_post`                              | PHP lit le corps POST (`php://input`)                            |
| `go_read_cookies`                           | PHP lit les cookies                                              |
| `go_write_headers`                          | PHP envoie les en-têtes de réponse                               |
| `go_sapi_flush`                             | PHP vide le tampon de sortie                                     |
| `go_log_attrs`                              | PHP journalise un message structuré                              |

Toutes ces fonctions reçoivent un paramètre `threadIndex` identifiant le thread appelant. Il s'agit d'une variable locale au thread en C (`__thread uintptr_t thread_index`), définie lors de l'initialisation du thread.

### Boucle principale des threads C

Chaque thread PHP exécute `php_thread()` dans `frankenphp.c` :

```c
// frankenphp.c: boucle principale d'exécution des scripts de php_thread()
while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
    php_request_startup();
    php_execute_script(&file_handle);
    php_request_shutdown();
    go_frankenphp_after_script_execution(thread_index, exit_status);
}
```

Les bailouts (erreurs PHP fatales) sont interceptés par `zend_catch`, qui marque le thread comme défaillant et force le nettoyage.

### Gestion de la mémoire à travers la frontière CGO

- **Chaînes Go → C** : `C.CString()` alloue avec `malloc()`. Le côté C est responsable de la libération (par exemple, `frankenphp_free_request_context()` libère les données des cookies).
- **Épinglage des chaînes Go** : `phpThread` (dans `phpthread.go`) embarque le [`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner) de Go. `thread.Pin()` / `thread.Unpin()` gardent en vie la mémoire Go référencée depuis C sans la copier. Le thread est désépinglé après chaque exécution de script.
- **Mémoire PHP** : Gérée par le gestionnaire de mémoire de Zend (`emalloc`/`efree`). Libérée automatiquement à la fin de la requête.

## Mise à l'échelle automatique des threads de FrankenPHP

FrankenPHP peut adapter automatiquement le nombre de threads PHP en fonction de la demande (`scaling.go`).

### Configuration de la mise à l'échelle automatique

- `num_threads` : Threads lancés au démarrage pour les requêtes qu'aucun worker ne sert, les threads worker s'y ajoutent
- `max_threads` : Nombre maximal de threads autorisés, workers et threads auto-dimensionnés inclus

### Augmentation du nombre de threads

Une goroutine dédiée lit depuis un canal `scaleChan` sans tampon :

1. Un gestionnaire de requêtes ne trouve pas de thread disponible
2. Il envoie le contexte de la requête à `scaleChan`
3. La goroutine de mise à l'échelle vérifie :
   - La requête est-elle bloquée depuis assez longtemps ? (minimum 5 ms)
   - L'utilisation du CPU est-elle inférieure au seuil ? (80 %)
   - La limite de threads est-elle atteinte ?
4. Si toutes les vérifications réussissent, un nouveau thread est démarré et assigné

### Réduction du nombre de threads

Une goroutine distincte recherche périodiquement (toutes les 5 s) les threads auto-dimensionnés inactifs. Les threads à l'état `Ready` inactifs depuis plus de `maxIdleTime` (5 s par défaut) passent à l'état `Inactive` (jusqu'à 10 par cycle). Ils ne sont pas complètement arrêtés : un chemin de code existe pour cela, mais il est actuellement désactivé car certaines extensions PECL ont des fuites de mémoire et empêchent les threads de s'arrêter proprement.

## Sandboxing de l'environnement par thread

FrankenPHP isole les variables d'environnement par thread :

1. Au démarrage, le thread principal prend un instantané de `os.Environ()` dans `main_thread_env` (une `HashTable` PHP).
2. `$_SERVER` est construit à partir d'une copie de `main_thread_env` et des variables spécifiques à la requête (dans `frankenphp_register_server_vars`). Il est reconstruit pour chaque requête, y compris à chaque itération d'un script worker.
3. `$_ENV` est rempli à partir du même instantané via le hook `php_import_environment_variables` de PHP. En mode classique, cela se produit une fois par exécution de script ; en mode worker, cela se produit une fois au démarrage du script worker et `$_ENV` n'est **pas** reconstruit entre les requêtes du worker, c'est pourquoi les écritures dans `$_ENV` fuient d'une requête à l'autre (voir [Mode worker](worker.md)).
4. `frankenphp_getenv()` recherche une variable dans des couches locales au thread, la première correspondance l'emporte : `sandboxed_env` (écritures et suppressions de `putenv()`), `prepared_env` (l'`env` de la requête courante, libéré après chaque requête du worker), `worker_env` (l'`env` du script worker, conservé pour toutes ses requêtes), puis `main_thread_env`. Les écritures de `putenv()` n'arrivent que dans `sandboxed_env` et ne modifient **jamais** l'environnement OS global du processus, de sorte qu'une valeur définie par une requête n'est visible ni du côté Go/Caddy, ni des processus enfants (`proc_open`, `exec`, ...), ni des autres threads. Cela évite aussi les accès concurrents à l'environnement C global.
5. `reset_sandboxed_environment()` libère `sandboxed_env` après chaque exécution de script PHP. En mode classique, cela a lieu à chaque requête ; en mode worker, cela n'a lieu que lorsque le script worker lui-même se termine, les écritures de `putenv()` sont donc visibles par les requêtes suivantes du worker sur le même thread jusqu'au redémarrage du script.

## Flux des requêtes (mode classique)

1. Une requête HTTP arrive à Caddy
2. Le module Caddy de FrankenPHP résout le chemin du script PHP
3. Un `frankenPHPContext` est créé avec la requête et les informations du script
4. Le contexte est envoyé à un thread classique disponible via `requestChan`
5. La méthode `beforeScriptExecution()` du thread renvoie le nom de fichier du script
6. La couche C exécute le script PHP
7. Pendant l'exécution, des callbacks Go gèrent les entrées/sorties (`go_ub_write`, `go_read_post`, etc.)
8. Après l'exécution, `afterScriptExecution()` signale la fin du traitement
9. La réponse est envoyée au client

## Flux des requêtes (mode worker)

1. Une requête HTTP arrive à Caddy
2. Le module Caddy de FrankenPHP résout le worker pour cette requête
3. Un `frankenPHPContext` est créé
4. Le contexte est envoyé au `requestChan` du worker ou au `requestChan` d'un thread spécifique
5. La méthode `waitForWorkerRequest()` du thread worker le reçoit
6. La fonction de rappel passée à `frankenphp_handle_request()` en PHP est invoquée
7. Une fois la fonction de rappel terminée, `go_frankenphp_finish_worker_request()` effectue le nettoyage
8. Le worker reprend la boucle à `waitForWorkerRequest()`
