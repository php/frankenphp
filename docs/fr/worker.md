---
title: "Mode worker de FrankenPHP : gardez votre application PHP en mémoire"
description: Exécutez FrankenPHP en mode worker pour maintenir votre application PHP bootstrappée entre les requêtes, réduire la surcharge de démarrage et servir les réponses en quelques millisecondes.
---

# Utilisation des workers FrankenPHP

Démarrez votre application une fois et gardez-la en mémoire.
FrankenPHP traitera les requêtes entrantes en quelques millisecondes.

## Démarrer des scripts workers FrankenPHP

### Exécuter un worker FrankenPHP avec Docker

Définissez la valeur de la variable d'environnement `FRANKENPHP_CONFIG` à `worker /path/to/your/worker/script.php` :

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker /app/path/to/your/worker/script.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Exécuter un worker FrankenPHP avec le binaire autonome

Utilisez l'option `--worker` de la commande `php-server` pour servir le contenu du répertoire courant en utilisant un worker :

```bash
frankenphp php-server --worker /path/to/your/worker/script.php
```

Si votre application PHP est [intégrée dans le binaire](embed.md), vous pouvez ajouter un `Caddyfile` personnalisé dans le répertoire racine de l'application.
Il sera utilisé automatiquement.

Il est également possible de [redémarrer le worker en cas de changement de fichier](config.md#surveillance-des-modifications-de-fichiers) avec l'option `--watch`.
La commande suivante déclenchera un redémarrage si un fichier se terminant par `.php` dans le répertoire `/path/to/your/app/` ou ses sous-répertoires est modifié :

```bash
frankenphp php-server --worker /path/to/your/worker/script.php --watch="/path/to/your/app/**/*.php"
```

Cette fonctionnalité est souvent utilisée en combinaison avec le [rechargement à chaud](hot-reload.md).

## Le mode worker pour Symfony

Consultez [la documentation du mode worker de Symfony pour FrankenPHP](symfony.md#mode-worker-de-symfony-avec-frankenphp).

## Le mode worker pour Laravel Octane

Consultez [la documentation de FrankenPHP pour Laravel Octane](laravel.md#laravel-octane).

## Écrire un script worker FrankenPHP personnalisé

L'exemple suivant montre comment créer votre propre script worker sans dépendre d'une bibliothèque tierce :

```php
<?php
// public/index.php

// Démarrer votre application
require __DIR__.'/vendor/autoload.php';

$myApp = new \App\Kernel();
$myApp->boot();

// Handler en dehors de la boucle pour de meilleures performances (moins de travail)
$handler = static function () use ($myApp) {
    try {
        // Appelé lorsqu'une requête est reçue,
        // les superglobales, php://input, etc., sont réinitialisés
        echo $myApp->handle($_GET, $_POST, $_COOKIE, $_FILES, $_SERVER);
    } catch (\Throwable $exception) {
        // `set_exception_handler` est appelé uniquement lorsque le script worker se termine,
        // ce qui peut ne pas être ce que vous attendez, alors interceptez et gérez les exceptions ici
        (new \MyCustomExceptionHandler)->handleException($exception);
    }
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);

    // Faire quelque chose après l'envoi de la réponse HTTP
    $myApp->terminate();

    // Appeler le ramasse-miettes pour réduire les chances qu'il soit déclenché au milieu de la génération d'une page
    gc_collect_cycles();

    if (!$keepRunning) break;
}

// Nettoyage
$myApp->shutdown();
```

Ensuite, démarrez votre application et utilisez la variable d'environnement `FRANKENPHP_CONFIG` pour configurer votre worker :

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Par défaut, 2 workers par CPU sont démarrés.
Vous pouvez également configurer le nombre de workers à démarrer :

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php 42" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Utiliser PSR-15

Si votre application utilise [PSR-15](https://www.php-fig.org/psr/psr-15/) plutôt que les superglobales, convertissez la requête et la réponse aux extrémités du handler avec [`nyholm/psr7`](https://github.com/Nyholm/psr7) et [`nyholm/psr7-server`](https://github.com/Nyholm/psr7-server) :

```console
composer require nyholm/psr7 nyholm/psr7-server psr/http-server-handler
```

```php
<?php
// public/index.php

require __DIR__.'/vendor/autoload.php';

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7Server\ServerRequestCreator;

$myApp = new \App\Kernel(); // implémente Psr\Http\Server\RequestHandlerInterface
$myApp->boot();

$psr17Factory = new Psr17Factory();
$creator = new ServerRequestCreator(
    $psr17Factory, // ServerRequestFactory
    $psr17Factory, // UriFactory
    $psr17Factory, // UploadedFileFactory
    $psr17Factory, // StreamFactory
);

$handler = static function () use ($myApp, $creator) {
    $response = $myApp->handle($creator->fromGlobals());

    http_response_code($response->getStatusCode());
    foreach ($response->getHeaders() as $name => $values) {
        foreach ($values as $value) {
            header("$name: $value", false);
        }
    }
    echo $response->getBody();
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);
    gc_collect_cycles();
    if (!$keepRunning) break;
}
```

### Redémarrer le worker après un certain nombre de requêtes

Comme PHP n'a pas été initialement conçu pour des processus de longue durée, de nombreuses bibliothèques et codes anciens présentent encore des fuites de mémoire.
Une solution pour utiliser ce type de code en mode worker est de redémarrer le script worker après avoir traité un certain nombre de requêtes :

Le code du worker précédent permet de configurer un nombre maximal de requêtes à traiter en définissant une variable d'environnement nommée `MAX_REQUESTS`.

### Redémarrer les workers manuellement

Bien qu'il soit possible de redémarrer les workers [en cas de changement de fichier](config.md#surveillance-des-modifications-de-fichiers), il est également possible de redémarrer tous les workers
de manière élégante via l'[API Admin de Caddy](https://caddyserver.com/docs/api). Si l'administration est activée dans votre
[Caddyfile](config.md#configuration-du-caddyfile), vous pouvez envoyer un ping à l'endpoint de redémarrage avec une simple requête POST comme celle-ci :

```bash
curl -X POST http://localhost:2019/frankenphp/workers/restart
```

### Échecs des workers

Si un script worker plante avec un code de sortie non nul, FrankenPHP le redémarrera avec une stratégie de backoff exponentielle.
Si le script worker reste en place plus longtemps que le dernier backoff × 2,
il ne pénalisera pas le script worker et le redémarrera à nouveau.
Toutefois, si le script worker continue d'échouer avec un code de sortie non nul dans un court laps de temps
(par exemple, une faute de frappe dans un script), FrankenPHP plantera avec l'erreur : `too many consecutive failures`.

Le nombre d'échecs consécutifs peut être configuré dans votre [Caddyfile](config.md#configuration-du-caddyfile) avec l'option `max_consecutive_failures` :

```caddyfile
frankenphp {
    worker {
        # ...
        max_consecutive_failures 10
    }
}
```

### Nombre de threads

Les threads workers s'ajoutent à `num_threads`, qui compte les threads restants pour les requêtes qu'aucun worker ne dessert, et `max_threads` limite l'ensemble du processus, workers compris.

Lorsqu'il n'est pas défini, `num_threads` prend par défaut ce qui reste de 2 fois le nombre de CPUs disponibles une fois que les workers ont leurs threads, un au minimum : un worker avec le `num` par défaut laisse un thread pour les autres requêtes.

## Comportement des superglobales

[Les superglobales PHP](https://www.php.net/manual/language.variables.superglobals.php) (`$_SERVER`, `$_ENV`, `$_GET`...)
se comportent comme suit :

- avant le premier appel à `frankenphp_handle_request()`, les superglobales contiennent des valeurs liées au script worker lui-même
- pendant et après l'appel à `frankenphp_handle_request()`, les superglobales contiennent des valeurs générées à partir de la requête HTTP traitée, chaque appel à `frankenphp_handle_request()` change les valeurs des superglobales

Pour accéder aux superglobales du script worker à l'intérieur de la fonction de rappel, vous devez les copier et importer la copie dans la portée de la fonction de rappel :

```php
<?php
// Copier la superglobale $_SERVER du worker avant le premier appel à frankenphp_handle_request()
$workerServer = $_SERVER;

$handler = static function () use ($workerServer) {
    var_dump($_SERVER); // $_SERVER lié à la requête
    var_dump($workerServer); // $_SERVER du script worker
};

// ...
```

La plupart des superglobales (`$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER`, `$_REQUEST`) sont automatiquement réinitialisées entre les requêtes.
Cependant, **`$_ENV` n'est actuellement pas réinitialisée entre les requêtes**.
Cela signifie que toute modification apportée à `$_ENV` pendant une requête persistera et sera visible par les requêtes suivantes traitées par le même thread worker.
Évitez de stocker des données spécifiques à une requête ou sensibles dans `$_ENV`.

## Persistance de l'état

Comme le mode worker maintient le processus PHP en vie entre les requêtes, FrankenPHP réinitialise uniquement l'état lié à la requête HTTP en cours de traitement : les superglobales (sauf `$_ENV`), le corps de la requête, les en-têtes de réponse et la sortie, ainsi que la session.
Tout le reste est partagé entre les requêtes traitées par le même thread, comme dans un script CLI de longue durée, notamment :

- **Variables statiques** : les variables déclarées avec `static` à l'intérieur de fonctions ou de méthodes conservent leurs valeurs entre les requêtes.
- **Propriétés statiques des classes** : les propriétés statiques des classes persistent entre les requêtes.
- **Variables globales** : les variables de la portée globale du script worker persistent entre les requêtes.
- **Caches en mémoire** : toutes les données stockées en mémoire (tableaux, objets) en dehors du gestionnaire de requêtes persistent.
- **Paramètres du moteur d'exécution** : les modifications apportées avec `ini_set()`, `stream_context_set_default()`, `date_default_timezone_set()`, `chdir()`, `stream_wrapper_register()`, `set_error_handler()` ou `set_exception_handler()` restent en vigueur pour les requêtes ultérieures. Ne stockez jamais de valeurs spécifiques à une requête ou à un utilisateur, telles que des identifiants dans le contexte de flux par défaut : passez plutôt un contexte explicite à chaque appel. Cela inclut `set_time_limit()`, qui modifie `max_execution_time` : après qu'une requête a appelé `set_time_limit(0)`, les requêtes ultérieures sur son thread n'ont plus de limite de temps.
- **État du moteur et des extensions** : `error_get_last()`, `libxml_get_errors()` et `libxml_get_last_error()` renvoient les erreurs laissées par une requête précédente. `http_get_last_response_headers()` renvoie les en-têtes de réponse du dernier appel HTTP effectué sur le thread, même par une requête précédente. `strtok()` continue la chaîne fournie par une requête précédente. `mt_rand()`, `rand()`, `shuffle()`, `str_shuffle()` et `array_rand()` partagent un générateur unique, initialisé lors de sa première utilisation ou par `mt_srand()` ou `srand()` et non réinitialisé entre les requêtes : les requêtes ultérieures poursuivent sa séquence. `lcg_value()` utilise également un générateur initialisé une fois par thread, que le code PHP ne peut pas réinitialiser. Les erreurs, en-têtes et chaînes peuvent contenir les données d'un autre client, et les valeurs aléatoires vues par un client peuvent lui permettre de prédire celles générées ultérieurement pour d'autres clients sur le même thread : réinitialisez-les comme indiqué ci-dessous.
- **Objets dans des cycles de référence** : le ramasse-miettes les détruit lorsque PHP le déclenche, éventuellement pendant le traitement d'une requête ultérieure, de sorte que leurs destructeurs s'exécutent dans cette requête et que leur sortie va à son client. Appelez `gc_collect_cycles()` après le retour de `frankenphp_handle_request()`, comme dans l'exemple ci-dessus.
- **Fonctions d'arrêt (shutdown functions)** : les rappels enregistrés avec `register_shutdown_function()` s'exécutent lorsque le script worker s'arrête, et non à la fin de la requête qui les a enregistrés, et restent en mémoire jusque-là. Si une requête arrête le script (`exit()`, une erreur fatale, un dépassement de délai), ils s'exécutent à l'intérieur de cette requête et leur sortie et leurs en-têtes vont à son client. Enregistrez-les une seule fois, en dehors du gestionnaire, et exécutez le travail propre à chaque requête à la fin du gestionnaire ou après le retour de `frankenphp_handle_request()`.
- **Paramètres à l'échelle du processus** : `umask()` et `setlocale()` modifient l'ensemble du processus FrankenPHP, et pas seulement le thread actuel. Le mode worker ne les restaure pas entre les requêtes, et dans tous les modes, ils affectent également les requêtes s'exécutant en même temps. Définissez-les une fois au démarrage, ou appelez `chmod()` sur les fichiers créés au lieu de modifier l'umask.

C'est un choix de conception et c'est ce qui rend le mode worker rapide. Cependant, cela demande de l'attention pour éviter des effets de bord involontaires :

```php
<?php
function getCounter(): int {
    static $count = 0;
    return ++$count; // S'incrémente d'une requête à l'autre !
}

$handler = static function () {
    echo getCounter(); // 1, 2, 3, ... pour chaque requête sur ce thread
};

while (\frankenphp_handle_request($handler)) {
    // ...
}
```

Lors de l'écriture de scripts workers, veillez à réinitialiser tout état spécifique à la requête entre les requêtes.
PHP fournit des fonctions pour réinitialiser l'état du moteur et des extensions listées ci-dessus :

```php
<?php
$handler = static function () {
    // ...
};
$timeLimit = (int) ini_get('max_execution_time');

while (\frankenphp_handle_request($handler)) {
    set_time_limit($timeLimit);
    error_clear_last();
    libxml_clear_errors(); // nécessite l'extension libxml
    http_clear_last_response_headers(); // PHP 8.4+
    mt_srand(); // réinitialise aléatoirement, comme en dehors du mode worker
}
```

Passez la chaîne à découper lors du premier appel à `strtok()` de chaque requête, au lieu de vous fier à un appel antérieur.
Préférez une instance de `Random\Randomizer` avec son propre moteur plutôt que d'initialiser le générateur global.
Générez des valeurs sensibles pour la sécurité, telles que des jetons et des mots de passe, avec `random_int()`, `random_bytes()` ou `Random\Randomizer` (son moteur par défaut est cryptographiquement sécurisé), jamais avec `mt_rand()`, `rand()` ou `lcg_value()`.

Des frameworks comme [Symfony](symfony.md) et [Laravel Octane](laravel.md) se chargent de réinitialiser la plupart des états pour vous, mais vous pourriez tout de même avoir besoin de réinitialiser vos propres services. Avec Symfony, les services qui conservent un état spécifique à la requête doivent implémenter [`Symfony\Contracts\Service\ResetInterface`](https://github.com/symfony/contracts/blob/main/Service/ResetInterface.php) afin d'être réinitialisés par le noyau entre les requêtes.
