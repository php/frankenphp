---
title: 使用 FrankenPHP Mercure hub 实现实时更新
description: FrankenPHP 内置 Mercure hub，可通过 HTTP 向浏览器推送实时事件，是 WebSocket 的更简单替代方案。
---

# 实时

FrankenPHP 配备了内置的 [Mercure](https://mercure.rocks) hub！
Mercure 允许将事件实时推送到所有连接的设备：它们将立即收到 JavaScript 事件。

它是 WebSocket 的便捷替代方案，使用简单，并且所有现代 Web 浏览器都原生支持！

![Mercure](../mercure-hub.png)

## 启用 Mercure

Mercure 支持默认处于禁用状态。
以下是同时启用 FrankenPHP 和 Mercure hub 的最小 `Caddyfile` 示例：

```caddyfile
# 响应的主机名
localhost

mercure {
    # 访问令牌的签发者，以及用于验证令牌的密钥
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # 允许匿名订阅者（无需访问令牌）
    anonymous
}

root public/
php_server
```

访问令牌必须在其 `iss` 声明中携带签署它的 `issuer` 的标识符。
`mercure_publish()` 不需要任何令牌：它在进程内直接发布。
`publisher` 块会启用 hub 的 POST 端点，从服务器外部发布时需要该端点，例如从 [CLI 命令](#从-cli-命令发布)发布。
如果没有它，hub 只接受来自 `mercure_publish()` 的更新。

> [!TIP]
>
> [Docker 镜像](docker.md)提供的[示例 `Caddyfile`](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)
> 已经包含一段被注释的 Mercure 配置，
> 并提供了便于配置它的环境变量。
>
> 取消注释 `/etc/frankenphp/Caddyfile` 中的 Mercure 部分即可启用它。

如果你使用 `encode` 指令启用压缩，请将 hub 排除在外：
压缩的 SSE 流会为每个订阅者消耗内存，并使 BREACH 类攻击成为可能。

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### 使用 `php-server`

`frankenphp php-server --mercure` 无需 `Caddyfile` 即可启动 hub，并通过环境变量进行配置：

- `MERCURE_PUBLISHER_JWT_KEY` 和 `MERCURE_SUBSCRIBER_JWT_KEY`（必需）：用于验证发布者和订阅者令牌的密钥
- `MERCURE_PUBLISHER_JWT_ALG` 和 `MERCURE_SUBSCRIBER_JWT_ALG`（默认值：`HS256`）：签署这些令牌所用的算法
- `MERCURE_TRUSTED_ISSUERS`（默认值：`https://localhost`）：令牌的 `iss` 声明中可接受的标识符，以逗号或空格分隔（示例 `Caddyfile` 从该变量中读取单个标识符）
- `MERCURE_RESOURCE_IDENTIFIER`（默认值：客户端所访问的 hub 的 URL）：令牌的 `aud` 声明必须包含的值；当 `--domain` 为空时请设置它，因为此时站点会响应任意 `Host`

令牌必须遵循[下文描述的格式](#使用-file_get_contents)：为 0.x hub 签发的令牌会被拒绝。

## 订阅更新

默认情况下，Mercure hub 位于 FrankenPHP 服务器的 `/.well-known/mercure` 路径。
要订阅更新，请使用原生的 [`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource) JavaScript 类：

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

## 发布更新

### 使用 `mercure_publish()`

FrankenPHP 提供了便捷的 `mercure_publish()` 函数，用于将更新发布到内置的 Mercure hub：

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// 写入 FrankenPHP 的日志
error_log("update $updateID published", 4);
```

完整的函数签名为：

```php
/**
 * @param string|string[] $topics 第一个主题是规范主题，其余为备用主题
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

匹配规范主题或任一备用主题的订阅者都会收到更新。
返回的字符串是更新的 ID，可用作 `Last-Event-ID` 以恢复流。

当更新违反协议时，`mercure_publish()` 会抛出 `ValueError`，尤其是在以下情况下：

- 某个主题指向 `/.well-known/mercure` 命名空间（该命名空间保留给 hub），或者为 `*`（保留给通配符匹配器）；
- `$id` 以 `#` 开头、为 `earliest`，或包含控制字符；
- `$type` 为 `mercure`（保留给 hub 生成的事件），或包含控制字符；
- `$data` 不是有效的 UTF-8；
- `$retry` 为负数。

当 `$topics` 是包含非字符串值的数组时，会抛出 `TypeError`。
当未配置 hub 或 hub 无法分发更新时，会抛出 `RuntimeException`。

#### 从 CLI 命令发布

`mercure_publish()` 仅在 Web 服务器和 worker 中可用。
`frankenphp php-cli` 不运行 hub，因此该函数在其中不存在。
诸如 cron 任务或队列消费者之类的命令需要改为通过 hub 的 POST 端点发布，
可使用 [`file_get_contents()`](#使用-file_get_contents) 或 [Symfony Mercure 组件](#使用-symfony-mercure)。

> [!WARNING]
>
> 请谨慎进行功能检测：包括 Symfony 和 Laravel 在内的许多框架都会在 CLI 中运行代码来构建服务容器和预热缓存。
> 在 CLI 中执行的 `function_exists('mercure_publish')` 调用会返回 `false`，而缓存的结果随后也会在 Web 服务器中禁用 `mercure_publish()`。
> 请在发布时检测该函数，而不是在构建容器或配置时检测。

### 使用 `file_get_contents()`

要将更新分发给已连接的订阅者，请向 Mercure hub 发送经过身份验证的 POST 请求，并附带 `topic` 和 `data` 参数：

```php
<?php
// public/publish.php

// 使用 Caddyfile 中配置的 "issuer" 的密钥签署的访问令牌
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// 写入 FrankenPHP 的日志
error_log("update $updateID published", 4);
```

该令牌是一个 [OAuth 2.0 访问令牌](https://www.rfc-editor.org/rfc/rfc9068)，使用 `Caddyfile` 中 `issuer` 块的密钥签署。
其头部必须包含 `"typ": "at+jwt"`，其载荷必须对更新的每个主题授予 `publish` 操作权限：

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

`iss` 必须是 `issuer` 块的标识符，`aud` 必须是 hub 的 URL。
有关授权的信息，请参阅 [Mercure 文档](https://mercure.rocks/docs/concepts/authorization)。

请使用可信的 [JWT 库](https://www.jwt.io/libraries?programming_language=php)动态生成这些令牌：协议要求设置过期时间，因此不能对其进行硬编码。

> [!WARNING]
>
> Mercure 协议 0.x 中使用 `mercure` 声明的令牌默认会被拒绝。
> FrankenPHP 在构建时启用了 hub 的 `deprecated_topic` 和 `deprecated_claim` 构建标签，因此在迁移期间，将 `protocol_version_compatibility 8` 添加到 `mercure` 块即可重新接受这些令牌。
> 此模式会放宽对访问令牌的验证：一旦你的客户端签发 1.0 令牌，请将其移除。

### 使用 Symfony Mercure

或者，你可以使用 [Symfony Mercure 组件](https://symfony.com/components/Mercure)，这是一个独立的 PHP 库。

该库负责处理 JWT 生成、更新发布以及订阅者基于 cookie 的授权。
对 Mercure 协议 1.0 的支持需要 symfony/mercure 0.8 或更高版本。

首先，使用 Composer 安装该库：

```console
composer require symfony/mercure lcobucci/jwt
```

然后，你可以像这样使用它：

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // 必须与 Caddyfile 中 publisher 的 jwt 相同

// 设置 JWT 令牌提供者，签发 Mercure 1.0 访问令牌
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
        // RFC 9068 要求：令牌的主体以及令牌签发给的客户端
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// 序列化更新并将其分发给 hub，由 hub 广播给客户端
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// 写入 FrankenPHP 的日志
error_log("update $updateID published", 4);
```

以下项目也原生支持 Mercure：

- [Laravel](laravel.md#mercure-支持)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
