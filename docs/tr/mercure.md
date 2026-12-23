---
title: FrankenPHP Mercure hub'ı ile gerçek zamanlı güncellemeler
description: FrankenPHP, WebSocket'lere daha basit bir alternatif olarak, gerçek zamanlı olayları HTTP üzerinden tarayıcılara göndermek için yerleşik bir Mercure hub'ı ile birlikte gelir.
---

# Gerçek zamanlı

FrankenPHP yerleşik bir [Mercure](https://mercure.rocks) hub ile birlikte gelir!
Mercure, olayları tüm bağlı cihazlara gerçek zamanlı olarak göndermeye olanak tanır: anında bir JavaScript olayı alırlar.

WebSocket'lere karşı kullanımı basit, kullanışlı bir alternatiftir ve tüm modern web tarayıcıları tarafından yerel olarak desteklenir!

![Mercure](../mercure-hub.png)

## Mercure'ü etkinleştirme

Mercure desteği varsayılan olarak devre dışıdır.
Hem FrankenPHP'yi hem de Mercure hub'ını etkinleştiren minimal bir `Caddyfile` örneği:

```caddyfile
# Yanıt verilecek ana bilgisayar adı
localhost

mercure {
    # Erişim token'larını veren taraf ve bunları doğrulayan anahtarlar
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # Anonim abonelere (erişim token'ı olmadan) izin verir
    anonymous
}

root public/
php_server
```

Erişim token'ları, onları imzalayan `issuer` tanımlayıcısını `iss` claim'inde taşımalıdır.
`mercure_publish()` herhangi bir token gerektirmez: doğrudan, süreç içinde yayımlar.
`publisher` bloğu, hub'ın POST uç noktasını etkinleştirir; bu uç nokta, örneğin [CLI komutlarından](#cli-komutlarından-yayımlama) olduğu gibi sunucunun dışından yayımlamak için gereklidir.
Bu blok olmadan hub yalnızca `mercure_publish()` işlevinden gelen güncellemeleri kabul eder.

> [!TIP]
>
> [Docker imajlarının](docker.md) sağladığı [örnek `Caddyfile`](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile),
> yapılandırma için kullanışlı ortam değişkenleri içeren, yorum satırı haline getirilmiş
> bir Mercure yapılandırmasını zaten içerir.
>
> Etkinleştirmek için `/etc/frankenphp/Caddyfile` içindeki Mercure bölümünün yorumunu kaldırın.

`encode` yönergesiyle sıkıştırmayı etkinleştirirseniz hub'ı bunun dışında tutun:
sıkıştırılmış SSE akışları abone başına bellek tüketir ve BREACH tarzı saldırılara olanak tanır.

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### `php-server` ile

`frankenphp php-server --mercure`, hub'ı `Caddyfile` olmadan, ortam değişkenleriyle yapılandırılmış olarak başlatır:

- `MERCURE_PUBLISHER_JWT_KEY` ve `MERCURE_SUBSCRIBER_JWT_KEY` (zorunlu): yayımcı ve abone token'larını doğrulayan anahtarlar
- `MERCURE_PUBLISHER_JWT_ALG` ve `MERCURE_SUBSCRIBER_JWT_ALG` (varsayılan: `HS256`): bu token'ların imzalandığı algoritmalar
- `MERCURE_TRUSTED_ISSUERS` (varsayılan: `https://localhost`): token'ların `iss` claim'inde kabul edilen, virgül veya boşlukla ayrılmış tanımlayıcılar (örnek `Caddyfile` bu değişkenden tek bir tanımlayıcı okur)
- `MERCURE_RESOURCE_IDENTIFIER` (varsayılan: istemcinin bağlandığı hub'ın URL'si): token'ların `aud` claim'inin içermesi gereken değer; `--domain` boş olduğunda bunu ayarlayın, çünkü site bu durumda her `Host` değerine yanıt verir

Token'lar [aşağıda açıklanan biçime](#file_get_contents-kullanma) uymalıdır: 0.x hub'ı için verilmiş olanlar reddedilir.

## Güncellemelere abone olma

Varsayılan olarak Mercure hub'ı, FrankenPHP sunucunuzun `/.well-known/mercure` yolunda kullanılabilir.
Güncellemelere abone olmak için yerel [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource) JavaScript sınıfını kullanın:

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

## Güncellemeleri yayımlama

### `mercure_publish()` kullanma

FrankenPHP, yerleşik Mercure hub'ına güncelleme yayımlamak için kullanışlı bir `mercure_publish()` işlevi sağlar:

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// FrankenPHP'nin günlüklerine yaz
error_log("update $updateID published", 4);
```

İşlevin tam imzası şöyledir:

```php
/**
 * @param string|string[] $topics İlk konu kanonik olandır, diğerleri alternatif konulardır
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

Kanonik konuyla veya alternatif konulardan herhangi biriyle eşleşen aboneler güncellemeyi alır.
Döndürülen dize, güncellemenin kimliğidir; bir akışı sürdürmek için `Last-Event-ID` olarak kullanılır.

`mercure_publish()`, güncelleme protokolü ihlal ettiğinde, özellikle şu durumlarda bir `ValueError` fırlatır:

- bir konu, hub'a ayrılmış olan `/.well-known/mercure` ad alanını hedeflediğinde veya joker eşleştiriciye ayrılmış olan `*` olduğunda;
- `$id`, `#` ile başladığında, `earliest` olduğunda veya kontrol karakterleri içerdiğinde;
- `$type`, hub'ın ürettiği olaylara ayrılmış olan `mercure` olduğunda veya kontrol karakterleri içerdiğinde;
- `$data` geçerli UTF-8 olmadığında;
- `$retry` negatif olduğunda.

`$topics`, dize olmayan bir değer içeren bir dizi olduğunda `TypeError` fırlatılır.
Hiçbir hub yapılandırılmadığında veya hub güncellemeyi gönderemediğinde `RuntimeException` fırlatılır.

#### CLI komutlarından yayımlama

`mercure_publish()` yalnızca web sunucusunda ve worker'larda kullanılabilir.
`frankenphp php-cli` hub'ı çalıştırmaz, bu nedenle işlev orada mevcut değildir.
Cron işleri veya kuyruk tüketicileri gibi komutlar bunun yerine hub'ın POST uç noktası üzerinden,
[`file_get_contents()`](#file_get_contents-kullanma) veya [Symfony Mercure Bileşeni](#symfony-mercure-kullanma) kullanarak yayımlar.

> [!WARNING]
>
> Özellik algılama konusunda dikkatli olun: Symfony ve Laravel dahil birçok framework, servis konteynerini oluşturmak ve önbellekleri ısıtmak için CLI'da kod çalıştırır.
> Orada değerlendirilen bir `function_exists('mercure_publish')` çağrısı `false` döndürür ve önbelleğe alınan sonuç, `mercure_publish()` işlevini web sunucusunda da devre dışı bırakır.
> İşlevin varlığını konteyneri veya yapılandırmayı oluştururken değil, yayımlarken kontrol edin.

### `file_get_contents()` kullanma

Bağlı abonelere bir güncelleme göndermek için Mercure hub'ına `topic` ve `data` parametreleriyle kimliği doğrulanmış bir POST isteği gönderin:

```php
<?php
// public/publish.php

// Caddyfile'da yapılandırılan "issuer" anahtarıyla imzalanmış bir erişim token'ı
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// FrankenPHP'nin günlüklerine yaz
error_log("update $updateID published", 4);
```

Token, `Caddyfile` dosyasındaki `issuer` bloğunun anahtarıyla imzalanmış bir [OAuth 2.0 erişim token'ıdır](https://www.rfc-editor.org/rfc/rfc9068).
Başlığı `"typ": "at+jwt"` içermeli, yükü (payload) ise güncellemenin her konusunda `publish` eylemine izin vermelidir:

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

`iss`, `issuer` bloğunun tanımlayıcısı, `aud` ise hub'ın URL'si olmalıdır.
Yetkilendirme hakkında [Mercure belgelerine](https://mercure.rocks/docs/concepts/authorization) bakın.

Bu token'ları güvenilir bir [JWT kütüphanesi](https://www.jwt.io/libraries?programming_language=php) kullanarak dinamik olarak oluşturun: protokol bir son kullanma tarihi gerektirir, bu nedenle koda sabit olarak yazılamazlar.

> [!WARNING]
>
> `mercure` claim'ini kullanan Mercure protokolü 0.x token'ları varsayılan olarak reddedilir.
> FrankenPHP, hub'ın `deprecated_topic` ve `deprecated_claim` derleme etiketleriyle derlenir; bu nedenle `mercure` bloğuna `protocol_version_compatibility 8` eklemek, geçiş sırasında bunların yeniden kabul edilmesini sağlar.
> Bu mod, erişim token'larının doğrulamasını gevşetir: istemcileriniz 1.0 token'ları vermeye başladığında kaldırın.

### Symfony Mercure kullanma

Alternatif olarak, bağımsız bir PHP kütüphanesi olan [Symfony Mercure Bileşenini](https://symfony.com/components/Mercure) kullanabilirsiniz.

Bu kütüphane JWT oluşturmayı, güncelleme yayımlamayı ve aboneler için çerez tabanlı yetkilendirmeyi üstlenir.
Mercure protokolü 1.0 desteği symfony/mercure 0.8 veya üzerini gerektirir.

Önce kütüphaneyi Composer ile yükleyin:

```console
composer require symfony/mercure lcobucci/jwt
```

Ardından şu şekilde kullanabilirsiniz:

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Caddyfile'daki publisher jwt ile aynı olmalıdır

// Mercure 1.0 erişim token'ları veren JWT token sağlayıcısını ayarla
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
        // RFC 9068 gereği zorunlu: token'ın verildiği özne (subject) ve istemci
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// Güncellemeyi serileştir ve istemcilere yayınlayacak olan hub'a gönder
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// FrankenPHP'nin günlüklerine yaz
error_log("update $updateID published", 4);
```

Mercure ayrıca şunlar tarafından yerel olarak desteklenir:

- [Laravel](laravel.md#mercure-desteği)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
