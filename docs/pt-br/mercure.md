---
title: Atualizações em tempo real com o hub Mercure do FrankenPHP
description: O FrankenPHP vem com um hub Mercure integrado para enviar eventos em tempo real aos navegadores via HTTP, como uma alternativa mais simples aos WebSockets.
---

# Tempo real

O FrankenPHP vem com um hub [Mercure](https://mercure.rocks) integrado!
O Mercure permite que você envie eventos em tempo real para todos os
dispositivos conectados: eles receberão um evento JavaScript instantaneamente.

É uma alternativa conveniente aos WebSockets, simples de usar e suportada nativamente por todos os navegadores web modernos!

![Mercure](../mercure-hub.png)

## Habilitando o Mercure

O suporte ao Mercure está desabilitado por padrão.
Aqui está um exemplo mínimo de um `Caddyfile` que habilita tanto o FrankenPHP quanto o hub Mercure:

```caddyfile
# O nome do host para responder
localhost

mercure {
    # O emissor dos tokens de acesso e as chaves que os verificam
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # Permite assinantes anônimos (sem token de acesso)
    anonymous
}

root public/
php_server
```

Os tokens de acesso devem conter, na claim `iss`, o identificador do `issuer` pelo qual foram assinados.
`mercure_publish()` não precisa de nenhum token: ela publica diretamente, dentro do processo.
O bloco `publisher` habilita o endpoint POST do hub, necessário para publicar de fora do servidor, por exemplo, a partir de [comandos CLI](#publicando-a-partir-de-comandos-cli).
Sem ele, o hub só aceita atualizações de `mercure_publish()`.

> [!TIP]
>
> O [`Caddyfile` de exemplo](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)
> fornecido pelas [imagens Docker](docker.md) já inclui uma configuração comentada do Mercure
> com variáveis de ambiente convenientes para configurá-lo.
>
> Descomente a seção do Mercure em `/etc/frankenphp/Caddyfile` para habilitá-lo.

Se você habilitar a compressão com a diretiva `encode`, exclua o hub dela:
streams SSE comprimidos consomem memória por assinante e possibilitam ataques do tipo BREACH.

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### Com `php-server`

`frankenphp php-server --mercure` inicia o hub sem um `Caddyfile`, configurado por variáveis de ambiente:

- `MERCURE_PUBLISHER_JWT_KEY` e `MERCURE_SUBSCRIBER_JWT_KEY` (obrigatórias): as chaves que verificam os tokens dos publicadores e dos assinantes
- `MERCURE_PUBLISHER_JWT_ALG` e `MERCURE_SUBSCRIBER_JWT_ALG` (padrão: `HS256`): os algoritmos com os quais esses tokens são assinados
- `MERCURE_TRUSTED_ISSUERS` (padrão: `https://localhost`): os identificadores aceitos na claim `iss` dos tokens, separados por vírgulas ou espaços (o `Caddyfile` de exemplo lê um único identificador dessa variável)
- `MERCURE_RESOURCE_IDENTIFIER` (padrão: a URL do hub que o cliente contatou): o valor que a claim `aud` dos tokens deve conter; defina-a quando `--domain` estiver vazio, pois o site então responde a qualquer `Host`

Os tokens devem seguir [o formato descrito abaixo](#usando-file_get_contents): os emitidos para o hub 0.x são rejeitados.

## Assinando atualizações

Por padrão, o hub Mercure está disponível no caminho `/.well-known/mercure` do seu servidor FrankenPHP.
Para assinar atualizações, use a classe JavaScript nativa [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource):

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

## Publicando atualizações

### Usando `mercure_publish()`

O FrankenPHP fornece uma função conveniente, `mercure_publish()`, para publicar atualizações no hub Mercure integrado:

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// Escreve nos logs do FrankenPHP
error_log("update $updateID published", 4);
```

A assinatura completa da função é:

```php
/**
 * @param string|string[] $topics O primeiro tópico é o canônico, os demais são tópicos alternativos
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

Os assinantes que correspondem ao tópico canônico ou a qualquer um dos tópicos alternativos recebem a atualização.
A string retornada é o ID da atualização, a ser usado como `Last-Event-ID` para retomar um stream.

`mercure_publish()` lança um `ValueError` quando a atualização viola o protocolo, em especial quando:

- um tópico usa o namespace `/.well-known/mercure`, que é reservado ao hub, ou é `*`, que é reservado ao matcher curinga;
- `$id` começa com `#`, é `earliest` ou contém caracteres de controle;
- `$type` é `mercure`, que é reservado aos eventos gerados pelo hub, ou contém caracteres de controle;
- `$data` não é UTF-8 válido;
- `$retry` é negativo.

Um `TypeError` é lançado quando `$topics` é um array que contém um valor que não é uma string.
Uma `RuntimeException` é lançada quando nenhum hub está configurado ou quando o hub não consegue despachar a atualização.

#### Publicando a partir de comandos CLI

`mercure_publish()` só está disponível no servidor web e nos workers.
`frankenphp php-cli` não executa o hub, portanto a função não existe ali.
Comandos, como tarefas cron ou consumidores de filas, publicam por meio do endpoint POST do hub,
usando [`file_get_contents()`](#usando-file_get_contents) ou [o componente Symfony Mercure](#usando-o-symfony-mercure).

> [!WARNING]
>
> Tenha cuidado com a detecção de recursos: muitos frameworks, incluindo Symfony e Laravel, executam código na CLI para construir o contêiner de serviços e aquecer os caches.
> Uma chamada `function_exists('mercure_publish')` avaliada ali retorna `false`, e o resultado em cache então desabilita `mercure_publish()` também no servidor web.
> Detecte a função ao publicar, não ao construir o contêiner ou a configuração.

### Usando `file_get_contents()`

Para despachar uma atualização para os assinantes conectados, envie uma requisição POST autenticada ao hub Mercure com os parâmetros `topic` e `data`:

```php
<?php
// public/publish.php

// Um token de acesso assinado com a chave do "issuer" configurado no Caddyfile
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// Escreve nos logs do FrankenPHP
error_log("update $updateID published", 4);
```

O token é um [token de acesso OAuth 2.0](https://www.rfc-editor.org/rfc/rfc9068), assinado com a chave do bloco `issuer` do `Caddyfile`.
Seu cabeçalho deve conter `"typ": "at+jwt"`, e seu payload deve conceder a ação `publish` em todos os tópicos da atualização:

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

`iss` deve ser o identificador do bloco `issuer`, e `aud`, a URL do hub.
Consulte [a documentação do Mercure](https://mercure.rocks/docs/concepts/authorization) sobre autorização.

Gere esses tokens dinamicamente, usando uma [biblioteca JWT](https://www.jwt.io/libraries?programming_language=php) confiável: o protocolo exige uma data de expiração, portanto eles não podem ser fixos no código.

> [!WARNING]
>
> Os tokens do protocolo Mercure 0.x, que usam uma claim `mercure`, são rejeitados por padrão.
> O FrankenPHP é compilado com as tags de compilação `deprecated_topic` e `deprecated_claim` do hub, portanto adicionar `protocol_version_compatibility 8` ao bloco `mercure` faz com que eles voltem a ser aceitos durante uma migração.
> Esse modo flexibiliza a validação dos tokens de acesso: remova-o assim que seus clientes emitirem tokens 1.0.

### Usando o Symfony Mercure

Como alternativa, você pode usar o [componente Symfony Mercure](https://symfony.com/components/Mercure), uma biblioteca PHP independente.

Essa biblioteca cuida da geração de JWT, da publicação de atualizações e da autorização baseada em cookies para os assinantes.
O suporte ao protocolo Mercure 1.0 requer o symfony/mercure 0.8 ou posterior.

Primeiro, instale a biblioteca usando o Composer:

```console
composer require symfony/mercure lcobucci/jwt
```

Em seguida, você pode usá-la assim:

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Deve ser igual ao jwt do publisher no Caddyfile

// Configura o provedor de tokens JWT, que emite tokens de acesso do Mercure 1.0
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
        // Exigido pela RFC 9068: o sujeito e o cliente para o qual o token é emitido
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// Serializa a atualização e a despacha para o hub, que a transmitirá aos clientes
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// Escreve nos logs do FrankenPHP
error_log("update $updateID published", 4);
```

O Mercure também é suportado nativamente por:

- [Laravel](laravel.md#suporte-ao-mercure)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
