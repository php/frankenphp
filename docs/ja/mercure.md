---
title: FrankenPHPのMercureハブによるリアルタイム更新
description: FrankenPHPには、HTTP経由でブラウザにリアルタイムイベントをプッシュするMercureハブが組み込まれています。WebSocketよりシンプルな代替手段です。
---

# リアルタイム

FrankenPHPには組み込みの[Mercure](https://mercure.rocks)ハブが付属しています！
Mercureを使用すると、接続されているすべてのデバイスにリアルタイムイベントをプッシュでき、各デバイスは即座にJavaScriptイベントを受信します。

使い方がシンプルで、すべてのモダンなWebブラウザがネイティブにサポートする、WebSocketの便利な代替手段です！

![Mercure](../mercure-hub.png)

## Mercureの有効化

Mercureのサポートはデフォルトで無効になっています。
以下は、FrankenPHPとMercureハブの両方を有効にする`Caddyfile`の最小限の例です：

```caddyfile
# レスポンスするホスト名
localhost

mercure {
    # アクセストークンのissuerと、トークンを検証する鍵
    issuer https://localhost {
        publisher {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
        subscriber {
            jwt !ChangeThisMercureHubJWTSecretKey!
        }
    }
    # 匿名のサブスクライバー（アクセストークンなし）を許可
    anonymous
}

root public/
php_server
```

アクセストークンの`iss`クレームには、トークンに署名した`issuer`の識別子が含まれている必要があります。
`mercure_publish()`にはトークンは不要です。プロセス内で直接パブリッシュします。
`publisher`ブロックは、[CLIコマンド](#cliコマンドからのパブリッシュ)など、サーバーの外部からパブリッシュするために必要なハブのPOSTエンドポイントを有効にします。
このブロックがない場合、ハブは`mercure_publish()`からの更新のみを受け付けます。

> [!TIP]
>
> [Dockerイメージ](docker.md)が提供する[サンプルの`Caddyfile`](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)には、
> コメントアウトされたMercureの設定と、
> それを設定するための便利な環境変数がすでに含まれています。
>
> 有効にするには、`/etc/frankenphp/Caddyfile`のMercureセクションのコメントを外してください。

`encode`ディレクティブで圧縮を有効にする場合は、ハブを圧縮の対象から除外してください。
SSEストリームを圧縮すると、サブスクライバーごとにメモリを消費し、BREACH型の攻撃が可能になります。

```caddyfile
@compressible not path /.well-known/mercure
encode @compressible zstd br gzip
```

### `php-server`を使用する場合

`frankenphp php-server --mercure`は、`Caddyfile`なしでハブを起動します。設定には環境変数を使用します：

- `MERCURE_PUBLISHER_JWT_KEY`と`MERCURE_SUBSCRIBER_JWT_KEY`（必須）: パブリッシャーとサブスクライバーのトークンを検証する鍵
- `MERCURE_PUBLISHER_JWT_ALG`と`MERCURE_SUBSCRIBER_JWT_ALG`（デフォルト: `HS256`）: これらのトークンの署名に使用するアルゴリズム
- `MERCURE_TRUSTED_ISSUERS`（デフォルト: `https://localhost`）: トークンの`iss`クレームで受け付ける識別子。カンマまたはスペースで区切ります（サンプルの`Caddyfile`は、この変数から単一の識別子を読み取ります）
- `MERCURE_RESOURCE_IDENTIFIER`（デフォルト: クライアントが接続したハブのURL）: トークンの`aud`クレームに含まれている必要がある値。`--domain`が空の場合、サイトは任意の`Host`に応答するため、この値を設定してください

トークンは[後述の形式](#file_get_contentsの使用)に従う必要があります。0.xハブ用に発行されたトークンは拒否されます。

## 更新のサブスクライブ

デフォルトでは、MercureハブはFrankenPHPサーバーの`/.well-known/mercure`パスで利用できます。
更新をサブスクライブするには、ネイティブのJavaScriptクラス[`EventSource`](https://developer.mozilla.org/docs/Web/API/EventSource)を使用します：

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

## 更新のパブリッシュ

### `mercure_publish()`の使用

FrankenPHPは、組み込みのMercureハブに更新をパブリッシュするための便利な`mercure_publish()`関数を提供します：

```php
<?php
// public/publish.php

$updateID = mercure_publish('my-topic',  json_encode(['key' => 'value']));

// FrankenPHPのログに書き込む
error_log("update $updateID published", 4);
```

関数の完全なシグネチャは以下のとおりです：

```php
/**
 * @param string|string[] $topics 最初のトピックが正規トピックで、それ以外は代替トピック
 */
function mercure_publish(string|array $topics, string $data = '', bool $private = false, ?string $id = null, ?string $type = null, ?int $retry = null): string {}
```

正規トピックまたはいずれかの代替トピックに一致するサブスクライバーが更新を受信します。
返される文字列は更新のIDで、ストリームを再開する際に`Last-Event-ID`として使用します。

更新がプロトコルに違反している場合、`mercure_publish()`は`ValueError`をスローします。主なケースは以下のとおりです：

- トピックがハブ用に予約されている`/.well-known/mercure`名前空間を指している、またはワイルドカードマッチャー用に予約されている`*`である
- `$id`が`#`で始まる、`earliest`である、または制御文字を含んでいる
- `$type`がハブの生成するイベント用に予約されている`mercure`である、または制御文字を含んでいる
- `$data`が有効なUTF-8ではない
- `$retry`が負の値である

`$topics`が文字列以外の値を含む配列の場合は、`TypeError`がスローされます。
ハブが設定されていない場合、またはハブが更新のディスパッチに失敗した場合は、`RuntimeException`がスローされます。

#### CLIコマンドからのパブリッシュ

`mercure_publish()`は、Webサーバーとワーカーでのみ利用できます。
`frankenphp php-cli`はハブを実行しないため、この関数は存在しません。
cronジョブやキューコンシューマーなどのコマンドは、代わりに[`file_get_contents()`](#file_get_contentsの使用)または[Symfony Mercure Component](#symfony-mercureの使用)を使用して、
ハブのPOSTエンドポイント経由でパブリッシュします。

> [!WARNING]
>
> 機能検出には注意してください。SymfonyやLaravelを含む多くのフレームワークは、サービスコンテナの構築やキャッシュのウォームアップのためにCLIでコードを実行します。
> そこで評価された`function_exists('mercure_publish')`の呼び出しは`false`を返し、その結果がキャッシュされると、Webサーバーでも`mercure_publish()`が無効になります。
> 関数の検出は、コンテナや設定の構築時ではなく、パブリッシュ時に行ってください。

### `file_get_contents()`の使用

接続中のサブスクライバーに更新をディスパッチするには、`topic`と`data`パラメータを指定して、認証済みのPOSTリクエストをMercureハブに送信します：

```php
<?php
// public/publish.php

// Caddyfileで設定した "issuer" の鍵で署名されたアクセストークン
$jwt = generate_access_token();

$updateID = file_get_contents('https://localhost/.well-known/mercure', context: stream_context_create(['http' => [
    'method'  => 'POST',
    'header'  => "Content-type: application/x-www-form-urlencoded\r\nAuthorization: Bearer " . $jwt,
    'content' => http_build_query([
        'topic' => 'my-topic',
        'data' => json_encode(['key' => 'value']),
    ]),
]]));

// FrankenPHPのログに書き込む
error_log("update $updateID published", 4);
```

トークンは[OAuth 2.0アクセストークン](https://www.rfc-editor.org/rfc/rfc9068)で、`Caddyfile`の`issuer`ブロックの鍵で署名します。
ヘッダーには`"typ": "at+jwt"`が含まれ、ペイロードでは更新のすべてのトピックに対する`publish`アクションが許可されている必要があります：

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

`iss`は`issuer`ブロックの識別子、`aud`はハブのURLでなければなりません。
認可については[Mercureのドキュメント](https://mercure.rocks/docs/concepts/authorization)を参照してください。

これらのトークンは、信頼できる[JWTライブラリ](https://www.jwt.io/libraries?programming_language=php)を使用して動的に生成してください。プロトコルは有効期限を必須としているため、ハードコードすることはできません。

> [!WARNING]
>
> `mercure`クレームを使用するMercureプロトコル0.xのトークンは、デフォルトで拒否されます。
> FrankenPHPはハブの`deprecated_topic`および`deprecated_claim`ビルドタグを付けてビルドされているため、移行中は`mercure`ブロックに`protocol_version_compatibility 8`を追加することで、これらのトークンを再び受け付けることができます。
> このモードではアクセストークンの検証が緩和されます。クライアントが1.0のトークンを発行するようになったら削除してください。

### Symfony Mercureの使用

または、スタンドアロンのPHPライブラリである[Symfony Mercure Component](https://symfony.com/components/Mercure)を使用することもできます。

このライブラリは、JWTの生成、更新のパブリッシュ、サブスクライバー向けのCookieベースの認可を処理します。
Mercureプロトコル1.0のサポートには、symfony/mercure 0.8以降が必要です。

まず、Composerを使用してライブラリをインストールします：

```console
composer require symfony/mercure lcobucci/jwt
```

次に、以下のように使用します：

```php
<?php
// public/publish.php

require __DIR__ . '/../vendor/autoload.php';

const JWT_SECRET = '!ChangeThisMercureHubJWTSecretKey!'; // Caddyfileのpublisherのjwtと同じである必要があります

// Mercure 1.0アクセストークンを発行するJWTトークンプロバイダーをセットアップ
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
        // RFC 9068で必須: トークンのサブジェクトと発行先のクライアント
        'sub' => 'https://localhost',
        'client_id' => 'https://localhost',
    ],
);

$hub = new \Symfony\Component\Mercure\Hub(
    'https://localhost/.well-known/mercure',
    $provider,
    protocolVersion: \Symfony\Component\Mercure\ProtocolVersion::V1,
);
// 更新をシリアライズしてハブにディスパッチし、ハブがクライアントにブロードキャストする
$updateID = $hub->publish(new \Symfony\Component\Mercure\Update('my-topic', json_encode(['key' => 'value'])));

// FrankenPHPのログに書き込む
error_log("update $updateID published", 4);
```

Mercureは以下でもネイティブにサポートされています：

- [Laravel](laravel.md#mercureのサポート)
- [Symfony](https://symfony.com/doc/current/mercure.html)
- [API Platform](https://api-platform.com/docs/core/mercure/)
