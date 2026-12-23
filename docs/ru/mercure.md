---
title: Обновления в реальном времени с хабом Mercure в FrankenPHP
description: FrankenPHP поставляется со встроенным хабом Mercure для отправки событий в браузеры в реальном времени по HTTP, что служит более простой альтернативой WebSocket.
---

# Режим реального времени

FrankenPHP поставляется со встроенным хабом [Mercure](https://mercure.rocks)!
Mercure позволяет отправлять события в режиме реального времени на все подключённые устройства: они мгновенно получат JavaScript-событие.

Это удобная альтернатива WebSocket, простая в использовании и изначально поддерживаемая всеми современными веб-браузерами!

![Mercure](../mercure-hub.png)

## Включение Mercure

По умолчанию поддержка Mercure отключена.
Вот минимальный пример `Caddyfile`, включающего и FrankenPHP, и хаб Mercure:

```caddyfile
# Хостнейм, на который будет отвечать сервер
localhost

mercure {
    # Издатель токенов доступа и ключи для их проверки
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # Разрешает анонимных подписчиков (без токена доступа)
    anonymous
}

root public/
php_server
```

Токены доступа должны содержать в клейме `iss` идентификатор того `issuer`, которым они подписаны.
Функции `mercure_publish()` токен не нужен: она публикует обновления напрямую, внутри процесса.
Блок `publisher` включает POST-эндпоинт хаба, необходимый для публикации извне сервера, например из [CLI-команд](#публикация-из-cli-команд).
Без него хаб принимает обновления только от `mercure_publish()`.

> [!TIP]
>
> [Пример `Caddyfile`](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile),
> поставляемый с [Docker-образами](docker.md), уже содержит закомментированную конфигурацию Mercure
> с удобными переменными окружения для ее настройки.
>
> Раскомментируйте раздел Mercure в `/etc/frankenphp/Caddyfile`, чтобы включить его.

Если вы включаете сжатие с помощью директивы `encode`, исключите из него хаб:
сжатые SSE-потоки расходуют память на каждого подписчика и делают возможными атаки типа BREACH.

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### С помощью `php-server`

`frankenphp php-server --mercure` запускает хаб без `Caddyfile`, его настройка выполняется через переменные окружения:

- `MERCURE_PUBLISHER_JWT_KEY` и `MERCURE_SUBSCRIBER_JWT_KEY` (обязательные): ключи для проверки токенов издателей и подписчиков
- `MERCURE_PUBLISHER_JWT_ALG` и `MERCURE_SUBSCRIBER_JWT_ALG` (по умолчанию: `HS256`): алгоритмы, которыми подписаны эти токены
- `MERCURE_TRUSTED_ISSUERS` (по умолчанию: `https://localhost`): идентификаторы, допустимые в клейме `iss` токенов, разделенные запятыми или пробелами (пример `Caddyfile` считывает из этой переменной только один идентификатор)
- `MERCURE_RESOURCE_IDENTIFIER` (по умолчанию: URL хаба, к которому обратился клиент): значение, которое должен содержать клейм `aud` токенов; задайте его, если `--domain` пуст, так как в этом случае сайт отвечает на любой `Host`

Токены должны соответствовать [формату, описанному ниже](#использование-file_get_contents): токены, выпущенные для хаба версии 0.x, отклоняются.

## Подписка на обновления

По умолчанию хаб Mercure доступен по пути `/.well-known/mercure` вашего сервера FrankenPHP.
Чтобы подписаться на обновления, используйте нативный JavaScript-класс [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource):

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

## Публикация обновлений

### Использование `mercure_publish()`

FrankenPHP предоставляет удобную функцию `mercure_publish()` для публикации обновлений во встроенном хабе Mercure:

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// Запись в логи FrankenPHP
error_log("update $updateID published", 4);
```

Полная сигнатура функции:

```php
/**
 * @param string|string[] $topics Первый топик является каноническим, остальные являются альтернативными
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

Обновление получают подписчики, соответствующие каноническому топику или любому из альтернативных.
Возвращаемая строка содержит ID обновления, который можно использовать как `Last-Event-ID` для возобновления потока.

`mercure_publish()` выбрасывает `ValueError`, если обновление нарушает протокол, в частности когда:

- топик относится к пространству имен `/.well-known/mercure`, зарезервированному для хаба, или равен `*`, что зарезервировано для сопоставителя с подстановочным знаком;
- `$id` начинается с `#`, равен `earliest` или содержит управляющие символы;
- `$type` равен `mercure`, что зарезервировано для событий, создаваемых хабом, или содержит управляющие символы;
- `$data` не является корректной строкой UTF-8;
- `$retry` отрицателен.

`TypeError` выбрасывается, если `$topics` является массивом, содержащим значение, которое не является строкой.
`RuntimeException` выбрасывается, если хаб не настроен или если ему не удалось разослать обновление.

#### Публикация из CLI-команд

Функция `mercure_publish()` доступна только в веб-сервере и воркерах.
`frankenphp php-cli` не запускает хаб, поэтому там эта функция не существует.
Команды, такие как задачи cron или обработчики очередей, публикуют обновления через POST-эндпоинт хаба
с помощью [`file_get_contents()`](#использование-file_get_contents) или [компонента Symfony Mercure](#использование-symfony-mercure).

> [!WARNING]
>
> Будьте осторожны с проверкой наличия функции: многие фреймворки, включая Symfony и Laravel, выполняют код в CLI для сборки контейнера сервисов и прогрева кэша.
> Вызов `function_exists('mercure_publish')`, выполненный там, возвращает `false`, и закэшированный результат затем отключает `mercure_publish()` и в веб-сервере.
> Проверяйте наличие функции при публикации, а не при сборке контейнера или конфигурации.

### Использование `file_get_contents()`

Чтобы разослать обновление подключенным подписчикам, отправьте в хаб Mercure аутентифицированный POST-запрос с параметрами `topic` и `data`:

```php
<?php
// public/publish.php

// Токен доступа, подписанный ключом "issuer", настроенного в Caddyfile
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// Запись в логи FrankenPHP
error_log("update $updateID published", 4);
```

Токен представляет собой [токен доступа OAuth 2.0](https://www.rfc-editor.org/rfc/rfc9068), подписанный ключом из блока `issuer` в `Caddyfile`.
Его заголовок должен содержать `"typ": "at+jwt"`, а полезная нагрузка должна разрешать действие `publish` для каждого топика обновления:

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

`iss` должен быть идентификатором блока `issuer`, а `aud` должен быть URL хаба.
Подробнее об авторизации см. в [документации Mercure](https://mercure.rocks/docs/concepts/authorization).

Генерируйте эти токены динамически с помощью надежной [библиотеки JWT](https://www.jwt.io/libraries?programming_language=php): протокол требует указывать срок действия, поэтому их нельзя жестко прописать в коде.

> [!WARNING]
>
> Токены протокола Mercure 0.x, использующие клейм `mercure`, по умолчанию отклоняются.
> FrankenPHP собирается с тегами сборки хаба `deprecated_topic` и `deprecated_claim`, поэтому добавление `protocol_version_compatibility 8` в блок `mercure` позволяет снова принимать их на время миграции.
> Этот режим ослабляет проверку токенов доступа: удалите его, как только ваши клиенты начнут выпускать токены версии 1.0.

### Использование Symfony Mercure

В качестве альтернативы вы можете использовать [компонент Symfony Mercure](https://symfony.com/components/Mercure), самостоятельную PHP-библиотеку.

Эта библиотека отвечает за генерацию JWT, публикацию обновлений, а также авторизацию подписчиков на основе cookie.
Для поддержки протокола Mercure 1.0 требуется symfony/mercure версии 0.8 или новее.

Сначала установите библиотеку с помощью Composer:

```console
composer require symfony/mercure lcobucci/jwt
```

Затем вы можете использовать ее следующим образом:

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Должен совпадать с jwt блока publisher в Caddyfile

// Настройка провайдера JWT-токенов, выпускающего токены доступа Mercure 1.0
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
        // Требуется RFC 9068: субъект и клиент, которым выдан токен
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// Сериализовать обновление и отправить его в хаб, который разошлет его клиентам
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// Запись в логи FrankenPHP
error_log("update $updateID published", 4);
```

Mercure также изначально поддерживается в:

- [Laravel](laravel.md#поддержка-mercure)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
