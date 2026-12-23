---
title: frankenphp_log()とCaddyによるFrankenPHPのロギング
description: FrankenPHPでfrankenphp_log()またはerror_log()を使用してPHPからログを出力し、Caddyのロギングシステムを通じてDatadog、Loki、Elastic向けのJSONとして送ります。
---

# ロギング

> [!TIP]
> ロギングは、FrankenPHPのオブザーバビリティの一部です。リアルタイム監視やメトリクスを含む全体像については、[オブザーバビリティ](observability.md)ページを参照してください。

FrankenPHPは[Caddyのロギングシステム](https://caddyserver.com/docs/logging)とシームレスに統合されています。
標準のPHP関数を使用してメッセージをログに記録することも、
高度な構造化ロギング機能を備えた専用の`frankenphp_log()`関数を利用することもできます。

## `frankenphp_log()`

`frankenphp_log()`関数を使用すると、PHPアプリケーションから構造化ログを直接出力できます。
これにより、Datadog、Grafana Loki、Elasticなどのプラットフォームへの取り込みや、OpenTelemetryのサポートがはるかに容易になります。

内部では、`frankenphp_log()`は[Goの`log/slog`パッケージ](https://pkg.go.dev/log/slog)をラップし、豊富なロギング機能を提供します。

これらのログには、重大度レベルとオプションのコンテキストデータが含まれます。

```php
function frankenphp_log(string $message, int $level = FRANKENPHP_LOG_LEVEL_INFO, array $context = []): void
```

### パラメータ

- **`message`**: ログメッセージの文字列。
- **`level`**: ログの重大度レベル。任意の整数を指定できます。一般的なレベルには便利な定数が用意されています：`FRANKENPHP_LOG_LEVEL_DEBUG`（`-4`）、`FRANKENPHP_LOG_LEVEL_INFO`（`0`）、`FRANKENPHP_LOG_LEVEL_WARN`（`4`）、`FRANKENPHP_LOG_LEVEL_ERROR`（`8`）。デフォルトは`FRANKENPHP_LOG_LEVEL_INFO`です。
- **`context`**: ログエントリに含める追加データの連想配列。

### 例

```php
<?php

// シンプルな情報メッセージをログに記録
frankenphp_log("Hello from FrankenPHP!");

// コンテキストデータ付きの警告をログに記録
frankenphp_log(
    "Memory usage high",
    FRANKENPHP_LOG_LEVEL_WARN,
    [
        'current_usage' => memory_get_usage(),
        'peak_usage' => memory_get_peak_usage(),
    ],
);

```

ログを表示すると（例えば`docker compose logs`を使用）、出力は構造化されたJSONとして表示されます：

```json
{"level":"info","ts":1704067200,"logger":"frankenphp","msg":"Hello from FrankenPHP!"}
{"level":"warn","ts":1704067200,"logger":"frankenphp","msg":"Memory usage high","current_usage":10485760,"peak_usage":12582912}
```

`frankenphp_log()`は`frankenphp php-cli`でも利用でき、その場合は標準エラー出力に書き込みます。
`php-cli`は`Caddyfile`をロードしないため、その`log`ディレクティブは適用されません。

## `error_log()`

FrankenPHPでは、標準の`error_log()`関数を使用したロギングも可能です。`$message_type`パラメータが`4`（SAPI）の場合、
これらのメッセージはCaddyのロガーに送られます。

デフォルトでは、`error_log()`で送信されたメッセージは非構造化テキストとして扱われます。
標準PHPライブラリに依存する既存のアプリケーションやライブラリとの互換性を保つのに役立ちます。

### error_log()の例

```php
error_log("Database connection failed", 4);
```

これはCaddyのログに表示され、多くの場合、PHPから出力されたことを示すプレフィックスが付きます。

> [!TIP]
> 本番環境でのオブザーバビリティを高めるには、`frankenphp_log()`を優先してください。
> レベル（Debug、Errorなど）でログをフィルタリングし、
> ロギング基盤で特定のフィールドを検索できます。
