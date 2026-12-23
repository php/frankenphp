---
title: Mises à jour en temps réel avec le hub Mercure de FrankenPHP
description: FrankenPHP est livré avec un hub Mercure intégré pour envoyer des événements en temps réel aux navigateurs via HTTP, une alternative plus simple aux WebSockets.
---

# Temps réel

FrankenPHP est livré avec un hub [Mercure](https://mercure.rocks) intégré !
Mercure permet de pousser des événements en temps réel vers tous les appareils connectés : ils recevront un événement JavaScript instantanément.

C'est une alternative pratique aux WebSockets, simple à utiliser et prise en charge nativement par tous les navigateurs web modernes !

![Mercure](../mercure-hub.png)

## Activer Mercure

La prise en charge de Mercure est désactivée par défaut.
Voici un exemple minimal de `Caddyfile` activant à la fois FrankenPHP et le hub Mercure :

```caddyfile
# Le nom d'hôte auquel répondre
localhost

mercure {
    # L'émetteur des jetons d'accès, et les clés qui les vérifient
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # Autorise les abonnés anonymes (sans jeton d'accès)
    anonymous
}

root public/
php_server
```

Les jetons d'accès doivent contenir, dans leur claim `iss`, l'identifiant de l'`issuer` qui les a signés.
`mercure_publish()` n'a besoin d'aucun jeton : la fonction publie directement, au sein du processus.
Le bloc `publisher` active l'endpoint POST du hub, nécessaire pour publier depuis l'extérieur du serveur, par exemple depuis des [commandes CLI](#publier-depuis-des-commandes-cli).
Sans lui, le hub n'accepte que les mises à jour provenant de `mercure_publish()`.

> [!TIP]
>
> Le [`Caddyfile` d'exemple](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)
> fourni par [les images Docker](docker.md) inclut déjà une configuration Mercure commentée
> avec des variables d'environnement pratiques pour la configurer.
>
> Décommentez la section Mercure dans `/etc/frankenphp/Caddyfile` pour l'activer.

Si vous activez la compression avec la directive `encode`, excluez-en le hub :
les flux SSE compressés consomment de la mémoire pour chaque abonné et permettent des attaques de type BREACH.

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### Avec `php-server`

`frankenphp php-server --mercure` démarre le hub sans `Caddyfile`, configuré par des variables d'environnement :

- `MERCURE_PUBLISHER_JWT_KEY` et `MERCURE_SUBSCRIBER_JWT_KEY` (obligatoires) : les clés vérifiant les jetons des éditeurs et des abonnés
- `MERCURE_PUBLISHER_JWT_ALG` et `MERCURE_SUBSCRIBER_JWT_ALG` (par défaut : `HS256`) : les algorithmes avec lesquels ces jetons sont signés
- `MERCURE_TRUSTED_ISSUERS` (par défaut : `https://localhost`) : les identifiants acceptés dans le claim `iss` des jetons, séparés par des virgules ou des espaces (le `Caddyfile` d'exemple lit un seul identifiant depuis cette variable)
- `MERCURE_RESOURCE_IDENTIFIER` (par défaut : l'URL du hub contactée par le client) : la valeur que le claim `aud` des jetons doit contenir ; définissez-la lorsque `--domain` est vide, car le site répond alors à n'importe quel `Host`

Les jetons doivent respecter [le format décrit ci-dessous](#utiliser-file_get_contents) : ceux émis pour le hub 0.x sont rejetés.

## S'abonner aux mises à jour

Par défaut, le hub Mercure est disponible sur le chemin `/.well-known/mercure` de votre serveur FrankenPHP.
Pour vous abonner aux mises à jour, utilisez la classe JavaScript native [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource) :

```html
<!-- public/index.html -->
<!doctype html>
<title>Mercure Example</title>
<script>
  const eventSource = new EventSource("/.well-known/mercure?match=my-topic");
  eventSource.onmessage = function (event) {
    console.log("New message:", event.data);
  };
</script>
```

## Publier des mises à jour

### Utiliser `mercure_publish()`

FrankenPHP fournit une fonction pratique, `mercure_publish()`, pour publier des mises à jour sur le hub Mercure intégré :

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// Écrire dans les logs de FrankenPHP
error_log("update $updateID published", 4);
```

La signature complète de la fonction est :

```php
/**
 * @param string|string[] $topics Le premier topic est le topic canonique, les autres sont des topics alternatifs
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

Les abonnés correspondant au topic canonique ou à l'un des topics alternatifs reçoivent la mise à jour.
La chaîne renvoyée est l'ID de la mise à jour, à utiliser comme `Last-Event-ID` pour reprendre un flux.

`mercure_publish()` lève une `ValueError` lorsque la mise à jour enfreint le protocole, notamment quand :

- un topic vise l'espace de noms `/.well-known/mercure`, réservé au hub, ou vaut `*`, réservé au matcher générique ;
- `$id` commence par `#`, vaut `earliest` ou contient des caractères de contrôle ;
- `$type` vaut `mercure`, réservé aux événements générés par le hub, ou contient des caractères de contrôle ;
- `$data` n'est pas de l'UTF-8 valide ;
- `$retry` est négatif.

Une `TypeError` est levée lorsque `$topics` est un tableau contenant une valeur qui n'est pas une chaîne.
Une `RuntimeException` est levée lorsqu'aucun hub n'est configuré, ou lorsque le hub ne parvient pas à diffuser la mise à jour.

#### Publier depuis des commandes CLI

`mercure_publish()` n'est disponible que dans le serveur web et les workers.
`frankenphp php-cli` n'exécute pas le hub, la fonction n'y existe donc pas.
Les commandes, comme les tâches cron ou les consommateurs de files d'attente, publient à la place via l'endpoint POST du hub,
en utilisant [`file_get_contents()`](#utiliser-file_get_contents) ou [le composant Mercure de Symfony](#utiliser-symfony-mercure).

> [!WARNING]
>
> Soyez prudent avec la détection de fonctionnalités : de nombreux frameworks, dont Symfony et Laravel, exécutent du code en CLI pour construire le conteneur de services et préchauffer les caches.
> Un appel à `function_exists('mercure_publish')` évalué à ce moment-là renvoie `false`, et le résultat mis en cache désactive ensuite `mercure_publish()` dans le serveur web également.
> Détectez la fonction au moment de publier, et non lors de la construction du conteneur ou de la configuration.

### Utiliser `file_get_contents()`

Pour diffuser une mise à jour aux abonnés connectés, envoyez une requête POST authentifiée au hub Mercure avec les paramètres `topic` et `data` :

```php
<?php
// public/publish.php

// Un jeton d'accès signé avec la clé de l'"issuer" configuré dans le Caddyfile
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// Écrire dans les logs de FrankenPHP
error_log("update $updateID published", 4);
```

Le jeton est un [jeton d'accès OAuth 2.0](https://www.rfc-editor.org/rfc/rfc9068), signé avec la clé du bloc `issuer` du `Caddyfile`.
Son en-tête doit contenir `"typ": "at+jwt"`, et son payload doit accorder l'action `publish` sur chaque topic de la mise à jour :

```json
{
  "iss": "https://localhost",
  "aud": "https://localhost/.well-known/mercure",
  "exp": 4102444800,
  "authorization_details": [
    {
      "type": "https://mercure.rocks/authorization-detail",
      "actions": ["publish"],
      "topics": [{ "match": "my-topic" }]
    }
  ]
}
```

`iss` doit être l'identifiant du bloc `issuer`, et `aud` l'URL du hub.
Consultez [la documentation de Mercure](https://mercure.rocks/docs/concepts/authorization) sur l'autorisation.

Générez ces jetons dynamiquement, à l'aide d'une [bibliothèque JWT](https://www.jwt.io/libraries?programming_language=php) de confiance : le protocole exige une date d'expiration, ils ne peuvent donc pas être codés en dur.

> [!WARNING]
>
> Les jetons du protocole Mercure 0.x, qui utilisent un claim `mercure`, sont rejetés par défaut.
> FrankenPHP est compilé avec les tags de compilation `deprecated_topic` et `deprecated_claim` du hub : ajouter `protocol_version_compatibility 8` au bloc `mercure` permet donc de les accepter à nouveau pendant une migration.
> Ce mode assouplit la validation des jetons d'accès : supprimez-le dès que vos clients émettent des jetons 1.0.

### Utiliser Symfony Mercure

Vous pouvez également utiliser le [composant Mercure de Symfony](https://symfony.com/components/Mercure), une bibliothèque PHP autonome.

Cette bibliothèque gère la génération des JWT, la publication des mises à jour ainsi que l'autorisation par cookie pour les abonnés.
La prise en charge du protocole Mercure 1.0 nécessite symfony/mercure 0.8 ou une version ultérieure.

Tout d'abord, installez la bibliothèque avec Composer :

```console
composer require symfony/mercure lcobucci/jwt
```

Ensuite, vous pouvez l'utiliser ainsi :

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Doit être identique au jwt du publisher dans le Caddyfile

// Configurer le fournisseur de jetons JWT, qui émet des jetons d'accès Mercure 1.0
$jwFactory = new \Symfony\Component\Mercure\Jwt\LcobucciFactory(
    JWT_SECRET,
    jwtLifetime: 3600,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
$provider = new \Symfony\Component\Mercure\Jwt\FactoryTokenProvider(
    $jwFactory,
    [new \Symfony\Component\Mercure\Jwt\Grant([\Symfony\Component\Mercure\Jwt\Grant::ACTION_PUBLISH], ['*'])],
    [
        'iss' => 'https://localhost',
        'aud' => 'https://localhost/.well-known/mercure',
        // Requis par la RFC 9068 : le sujet et le client pour lesquels le jeton est émis
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// Sérialiser la mise à jour et l'envoyer au hub, qui la diffusera aux clients
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// Écrire dans les logs de FrankenPHP
error_log("update $updateID published", 4);
```

Mercure est également pris en charge nativement par :

- [Laravel](laravel.md#prise-en-charge-de-mercure)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
