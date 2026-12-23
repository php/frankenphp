---
title: Actualizaciones en tiempo real con el hub Mercure de FrankenPHP
description: FrankenPHP incluye un hub Mercure integrado para enviar eventos en tiempo real a los navegadores a través de HTTP, como una alternativa más sencilla a WebSockets.
---

# Tiempo real

¡FrankenPHP incluye un hub [Mercure](https://mercure.rocks) integrado!
Mercure te permite enviar eventos en tiempo real a todos los dispositivos conectados: recibirán un evento JavaScript al instante.

¡Es una alternativa conveniente a WebSockets que es simple de usar y es soportada nativamente por todos los navegadores web modernos!

![Mercure](../mercure-hub.png)

## Habilitando Mercure

El soporte para Mercure está deshabilitado por defecto.
Aquí tienes un ejemplo mínimo de un `Caddyfile` que habilita tanto FrankenPHP como el hub Mercure:

```caddyfile
# El nombre de host al que responder
localhost

mercure {
    # El emisor de los tokens de acceso y las claves que los verifican
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # Permite suscriptores anónimos (sin token de acceso)
    anonymous
}

root public/
php_server
```

Los tokens de acceso deben llevar en su claim `iss` el identificador del `issuer` con el que fueron firmados.
`mercure_publish()` no necesita ningún token: publica directamente, dentro del proceso.
El bloque `publisher` habilita el endpoint POST del hub, necesario para publicar desde fuera del servidor, por ejemplo desde [comandos CLI](#publicar-desde-comandos-cli).
Sin él, el hub solo acepta actualizaciones de `mercure_publish()`.

> [!TIP]
>
> El [`Caddyfile` de ejemplo](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)
> proporcionado por [las imágenes Docker](docker.md) ya incluye una configuración comentada de Mercure
> con variables de entorno convenientes para configurarlo.
>
> Descomenta la sección Mercure en `/etc/frankenphp/Caddyfile` para habilitarla.

Si habilitas la compresión con la directiva `encode`, excluye el hub de ella:
los flujos SSE comprimidos consumen memoria por cada suscriptor y permiten ataques de tipo BREACH.

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### Con `php-server`

`frankenphp php-server --mercure` inicia el hub sin un `Caddyfile`, configurado mediante variables de entorno:

- `MERCURE_PUBLISHER_JWT_KEY` y `MERCURE_SUBSCRIBER_JWT_KEY` (obligatorias): las claves que verifican los tokens de los publicadores y suscriptores
- `MERCURE_PUBLISHER_JWT_ALG` y `MERCURE_SUBSCRIBER_JWT_ALG` (por defecto: `HS256`): los algoritmos con los que se firman estos tokens
- `MERCURE_TRUSTED_ISSUERS` (por defecto: `https://localhost`): los identificadores aceptados en el claim `iss` de los tokens, separados por comas o espacios (el `Caddyfile` de ejemplo lee un único identificador de esta variable)
- `MERCURE_RESOURCE_IDENTIFIER` (por defecto: la URL del hub con la que contactó el cliente): el valor que debe contener el claim `aud` de los tokens; establécela cuando `--domain` esté vacío, ya que entonces el sitio responde a cualquier `Host`

Los tokens deben seguir [el formato descrito más abajo](#usando-file_get_contents): los emitidos para el hub 0.x se rechazan.

## Suscribiéndose a actualizaciones

Por defecto, el hub Mercure está disponible en la ruta `/.well-known/mercure` de tu servidor FrankenPHP.
Para suscribirte a actualizaciones, usa la clase nativa [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource) de JavaScript:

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

## Publicando actualizaciones

### Usando `mercure_publish()`

FrankenPHP proporciona una función conveniente `mercure_publish()` para publicar actualizaciones en el hub Mercure integrado:

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// Escribir en los registros de FrankenPHP
error_log("update $updateID published", 4);
```

La firma completa de la función es:

```php
/**
 * @param string|string[] $topics El primer tema es el canónico, los demás son temas alternativos
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

Los suscriptores que coincidan con el tema canónico o con cualquiera de los temas alternativos reciben la actualización.
La cadena devuelta es el ID de la actualización, que se usa como `Last-Event-ID` para reanudar un flujo.

`mercure_publish()` lanza un `ValueError` cuando la actualización infringe el protocolo, en particular cuando:

- un tema apunta al espacio de nombres `/.well-known/mercure`, que está reservado para el hub, o es `*`, que está reservado para el matcher comodín;
- `$id` comienza con `#`, es `earliest` o contiene caracteres de control;
- `$type` es `mercure`, que está reservado para los eventos generados por el hub, o contiene caracteres de control;
- `$data` no es UTF-8 válido;
- `$retry` es negativo.

Se lanza un `TypeError` cuando `$topics` es un array que contiene un valor que no es una cadena.
Se lanza una `RuntimeException` cuando no hay ningún hub configurado, o cuando el hub no logra enviar la actualización.

#### Publicar desde comandos CLI

`mercure_publish()` solo está disponible en el servidor web y en los workers.
`frankenphp php-cli` no ejecuta el hub, por lo que la función no existe ahí.
Los comandos, como las tareas cron o los consumidores de colas, publican en su lugar a través del endpoint POST del hub,
usando [`file_get_contents()`](#usando-file_get_contents) o [el componente Symfony Mercure](#usando-symfony-mercure).

> [!WARNING]
>
> Ten cuidado con la detección de funciones: muchos frameworks, incluidos Symfony y Laravel, ejecutan código en CLI para construir el contenedor de servicios y precalentar las cachés.
> Una llamada a `function_exists('mercure_publish')` evaluada ahí devuelve `false`, y el resultado en caché deshabilita entonces `mercure_publish()` también en el servidor web.
> Detecta la función al publicar, no al construir el contenedor o la configuración.

### Usando `file_get_contents()`

Para enviar una actualización a los suscriptores conectados, envía una solicitud POST autenticada al hub Mercure con los parámetros `topic` y `data`:

```php
<?php
// public/publish.php

// Un token de acceso firmado con la clave del "issuer" configurado en el Caddyfile
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// Escribir en los registros de FrankenPHP
error_log("update $updateID published", 4);
```

El token es un [token de acceso OAuth 2.0](https://www.rfc-editor.org/rfc/rfc9068), firmado con la clave del bloque `issuer` del `Caddyfile`.
Su encabezado debe contener `"typ": "at+jwt"`, y su payload debe conceder la acción `publish` sobre cada tema de la actualización:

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

`iss` debe ser el identificador del bloque `issuer`, y `aud` la URL del hub.
Consulta [la documentación de Mercure](https://mercure.rocks/docs/concepts/authorization) sobre autorización.

Genera estos tokens dinámicamente, usando una [biblioteca JWT](https://www.jwt.io/libraries?programming_language=php) confiable: el protocolo exige una fecha de expiración, por lo que no pueden incluirse de forma fija en el código.

> [!WARNING]
>
> Los tokens del protocolo Mercure 0.x, que usan un claim `mercure`, se rechazan por defecto.
> FrankenPHP se compila con las etiquetas de compilación `deprecated_topic` y `deprecated_claim` del hub, por lo que agregar `protocol_version_compatibility 8` al bloque `mercure` hace que vuelvan a aceptarse durante una migración.
> Este modo relaja la validación de los tokens de acceso: elimínalo cuando tus clientes emitan tokens 1.0.

### Usando Symfony Mercure

Alternativamente, puedes usar el [componente Symfony Mercure](https://symfony.com/components/Mercure), una biblioteca PHP independiente.

Esta biblioteca maneja la generación de JWT, la publicación de actualizaciones así como la autorización basada en cookies para los suscriptores.
El soporte para el protocolo Mercure 1.0 requiere symfony/mercure 0.8 o posterior.

Primero, instala la biblioteca usando Composer:

```console
composer require symfony/mercure lcobucci/jwt
```

Luego, puedes usarla de la siguiente manera:

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Debe ser la misma que el jwt de publisher en el Caddyfile

// Configurar el proveedor de tokens JWT, que emite tokens de acceso de Mercure 1.0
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
        // Requerido por la RFC 9068: el sujeto y el cliente para los que se emite el token
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// Serializar la actualización y enviarla al hub, que la transmitirá a los clientes
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// Escribir en los registros de FrankenPHP
error_log("update $updateID published", 4);
```

Mercure también es soportado nativamente por:

- [Laravel](laravel.md#soporte-para-mercure)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
