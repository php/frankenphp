---
title: Aggiornamenti in tempo reale con l'hub Mercure di FrankenPHP
description: FrankenPHP include un hub Mercure integrato per inviare eventi in tempo reale ai browser tramite HTTP, come alternativa più semplice ai WebSocket.
---

# Real time

FrankenPHP viene fornito con un hub [Mercure](https://mercure.rocks) integrato!
Mercure consente di inviare eventi in tempo reale a tutti i dispositivi connessi: riceveranno immediatamente un evento JavaScript.

È una comoda alternativa ai WebSocket, semplice da usare e supportata nativamente da tutti i browser Web moderni!

![Mercure](../mercure-hub.png)

## Abilitare Mercure

Il supporto Mercure è disabilitato per impostazione predefinita.
Ecco un esempio minimo di `Caddyfile` che abilita sia FrankenPHP sia l'hub Mercure:

```caddyfile
# Hostname a cui rispondere
localhost

mercure {
    # L'emittente dei token di accesso e le chiavi che li verificano
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # Consente subscriber anonimi (senza token di accesso)
    anonymous
}

root public/
php_server
```

I token di accesso devono contenere, nel claim `iss`, l'identificatore dell'`issuer` che li ha firmati.
`mercure_publish()` non necessita di alcun token: pubblica direttamente, all'interno del processo.
Il blocco `publisher` abilita l'endpoint POST dell'hub, necessario per pubblicare dall'esterno del server, ad esempio dai [comandi CLI](#pubblicazione-da-comandi-cli).
Senza di esso, l'hub accetta solo aggiornamenti da `mercure_publish()`.

> [!TIP]
>
> L'[esempio di `Caddyfile`](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)
> fornito dalle [immagini Docker](docker.md) include già una configurazione Mercure commentata
> con comode variabili d'ambiente per configurarlo.
>
> Decommentare la sezione Mercure in `/etc/frankenphp/Caddyfile` per abilitarla.

Se si abilita la compressione con la direttiva `encode`, escludere l'hub:
i flussi SSE compressi consumano memoria per ogni subscriber e rendono possibili attacchi di tipo BREACH.

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### Con `php-server`

`frankenphp php-server --mercure` avvia l'hub senza un `Caddyfile`, configurato tramite variabili d'ambiente:

- `MERCURE_PUBLISHER_JWT_KEY` e `MERCURE_SUBSCRIBER_JWT_KEY` (obbligatorie): le chiavi che verificano i token dei publisher e dei subscriber
- `MERCURE_PUBLISHER_JWT_ALG` e `MERCURE_SUBSCRIBER_JWT_ALG` (predefinito: `HS256`): gli algoritmi con cui sono firmati questi token
- `MERCURE_TRUSTED_ISSUERS` (predefinito: `https://localhost`): gli identificatori accettati nel claim `iss` dei token, separati da virgole o spazi (il `Caddyfile` di esempio legge un solo identificatore da questa variabile)
- `MERCURE_RESOURCE_IDENTIFIER` (predefinito: l'URL dell'hub contattato dal client): il valore che il claim `aud` dei token deve contenere; impostarla quando `--domain` è vuoto, poiché in tal caso il sito risponde a qualsiasi `Host`

I token devono seguire [il formato descritto di seguito](#utilizzo-di-file_get_contents): quelli emessi per l'hub 0.x vengono rifiutati.

## Iscrizione agli aggiornamenti

Per impostazione predefinita, l'hub Mercure è disponibile nel percorso `/.well-known/mercure` del server FrankenPHP.
Per iscriversi agli aggiornamenti, utilizzare la classe JavaScript nativa [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource):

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

## Pubblicazione degli aggiornamenti

### Utilizzo di `mercure_publish()`

FrankenPHP fornisce una comoda funzione `mercure_publish()` per pubblicare aggiornamenti sull'hub Mercure integrato:

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// Scrive nel log di FrankenPHP
error_log("update $updateID published", 4);
```

La firma completa della funzione è:

```php
/**
 * @param string|string[] $topics Il primo topic è quello canonico, gli altri sono topic alternativi
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

I subscriber che corrispondono al topic canonico o a uno qualsiasi dei topic alternativi ricevono l'aggiornamento.
La stringa restituita è l'ID dell'aggiornamento, da utilizzare come `Last-Event-ID` per riprendere un flusso.

`mercure_publish()` genera un `ValueError` quando l'aggiornamento viola il protocollo, in particolare quando:

- un topic si riferisce allo spazio dei nomi `/.well-known/mercure`, riservato all'hub, oppure è `*`, riservato al matcher wildcard;
- `$id` inizia con `#`, è `earliest` o contiene caratteri di controllo;
- `$type` è `mercure`, riservato agli eventi generati dall'hub, o contiene caratteri di controllo;
- `$data` non è UTF-8 valido;
- `$retry` è negativo.

Viene generato un `TypeError` quando `$topics` è un array che contiene un valore che non è una stringa.
Viene generata una `RuntimeException` quando nessun hub è configurato o quando l'hub non riesce a inviare l'aggiornamento.

#### Pubblicazione da comandi CLI

`mercure_publish()` è disponibile solo nel server web e nei worker.
`frankenphp php-cli` non esegue l'hub, quindi lì la funzione non esiste.
I comandi, come i cron job o i consumer di code, pubblicano invece tramite l'endpoint POST dell'hub,
utilizzando [`file_get_contents()`](#utilizzo-di-file_get_contents) o [il componente Symfony Mercure](#utilizzo-di-symfony-mercure).

> [!WARNING]
>
> Prestare attenzione al rilevamento delle funzionalità: molti framework, tra cui Symfony e Laravel, eseguono codice in CLI per costruire il container dei servizi e precaricare le cache.
> Una chiamata a `function_exists('mercure_publish')` valutata in quel contesto restituisce `false`, e il risultato in cache disabilita poi `mercure_publish()` anche nel server web.
> Rilevare la funzione al momento della pubblicazione, non durante la costruzione del container o della configurazione.

### Utilizzo di `file_get_contents()`

Per inviare un aggiornamento ai subscriber connessi, inviare una richiesta POST autenticata all'hub Mercure con i parametri `topic` e `data`:

```php
<?php
// public/publish.php

// Un token di accesso firmato con la chiave dell'"issuer" configurato nel Caddyfile
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// Scrive nel log di FrankenPHP
error_log("update $updateID published", 4);
```

Il token è un [token di accesso OAuth 2.0](https://www.rfc-editor.org/rfc/rfc9068), firmato con la chiave del blocco `issuer` del `Caddyfile`.
Il suo header deve contenere `"typ": "at+jwt"` e il suo payload deve concedere l'azione `publish` su ogni topic dell'aggiornamento:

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

`iss` deve essere l'identificatore del blocco `issuer` e `aud` l'URL dell'hub.
Consultare la [documentazione Mercure](https://mercure.rocks/docs/concepts/authorization) sull'autorizzazione.

Generare questi token dinamicamente, utilizzando una [libreria JWT](https://www.jwt.io/libraries?programming_language=php) attendibile: il protocollo richiede una data di scadenza, quindi non possono essere scritti direttamente nel codice.

> [!WARNING]
>
> I token del protocollo Mercure 0.x, che utilizzano un claim `mercure`, vengono rifiutati per impostazione predefinita.
> FrankenPHP è compilato con i tag di build `deprecated_topic` e `deprecated_claim` dell'hub, quindi aggiungendo `protocol_version_compatibility 8` al blocco `mercure` vengono nuovamente accettati durante una migrazione.
> Questa modalità allenta la validazione dei token di accesso: rimuoverla non appena i client emettono token 1.0.

### Utilizzo di Symfony Mercure

In alternativa, si può utilizzare il [Componente Symfony Mercure](https://symfony.com/components/Mercure), una libreria PHP autonoma.

Questa libreria gestisce la generazione JWT, la pubblicazione degli aggiornamenti e l'autorizzazione basata su cookie per i subscriber.
Il supporto del protocollo Mercure 1.0 richiede symfony/mercure 0.8 o successivo.

Innanzitutto, installare la libreria utilizzando Composer:

```console
composer require symfony/mercure lcobucci/jwt
```

Si può quindi usare in questo modo:

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Deve coincidere con il jwt del publisher nel Caddyfile

// Imposta il provider di token JWT, che emette token di accesso Mercure 1.0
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
        // Richiesti dalla RFC 9068: il soggetto e il client a cui viene emesso il token
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// Serializza l'aggiornamento e lo invia all'hub, che lo trasmetterà ai client
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// Scrive nel log di FrankenPHP
error_log("update $updateID published", 4);
```

Mercure è nativamente supportato anche da:

- [Laravel](laravel.md#supporto-mercure)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
