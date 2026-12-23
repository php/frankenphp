---
title: FrankenPHPパフォーマンスチューニングガイド
description: スレッド数、ワーカーモード、glibcとmusl、Goランタイム、OPcache、JIT、Caddyfileオプションを設定し、FrankenPHPのスループット向上とレイテンシ低減を図ります。
---

# パフォーマンス

デフォルトでは、FrankenPHPはパフォーマンスと使いやすさのバランスが取れた構成を提供するよう設計されています。
ただし、適切な設定により、パフォーマンスを大幅に向上させることが可能です。

## FrankenPHPのスレッドとワーカーのチューニング

デフォルトでは、FrankenPHPは利用可能なCPUコア数の2倍のスレッドとワーカー（ワーカーモードで）を開始します。

適切な値は、アプリケーションの書き方、機能、ハードウェアに大きく依存します。
これらの値を変更することを強く推奨します。システムの安定性を最大限に高めるため、`max_threads` x `memory_limit` < `available_memory` とすることをお勧めします。これは、`max_threads` がプロセスが実行するすべてのスレッドを制限するためです。

適切な値を見つけるには、実際のトラフィックをシミュレートした負荷テストを実行するのが最も効果的です。
[k6](https://k6.io)や[Gatling](https://gatling.io)が有用なツールです。

スレッド数を設定するには、グローバルな `frankenphp` ディレクティブの `num_threads` オプションを使用します。

ワーカー数を変更するには、`frankenphp` ディレクティブの `worker` セクションにある `num` オプションを使用します。

`num_threads` はワーカーが処理しないリクエストを処理するスレッド数をカウントし、ワーカーが開始するスレッドはその上に上乗せされるため、ワーカーにより多くのスレッドを与えてもサイトの他の部分の容量が奪われることはありません。`max_threads` はワーカーを含めたプロセス全体を制限します。これは `auto` のメモリヒューリスティックが制限する対象です。起動ログには、これが合計されて `total_threads` および `worker_threads` として報告されます。

### `max_threads`

トラフィックがどのようなものになるかを正確に把握できれば理想ですが、実際のアプリケーションでは予測困難な挙動が多いものです。
`max_threads` [設定](config.md#caddyfileの設定) により、FrankenPHPは指定された制限まで実行時に追加スレッドを自動的に生成できます。
`max_threads` はトラフィックを処理するために必要なスレッド数を把握するのに役立ち、レイテンシのスパイクに対してサーバーをより回復力のあるものにできます。
`auto` に設定すると、制限は `php.ini` の `memory_limit` で利用可能なメモリを割ることで推定されます。
利用可能なメモリはシステムのメモリであり、Goランタイムのメモリ制限によって上限が定められます。`frankenphp run` および `frankenphp php-server` はこれをコンテナのメモリ制限の90%、または制限がない場合はシステムメモリの90%に設定します（`AUTOMEMLIMIT` でこの比率を変更できます）。また、`GOMEMLIMIT` で明示的に設定することもできます。計算できない場合（例えば `GOMEMLIMIT` を設定していないLinux以外の環境など）、`auto` は代わりに起動時に開始されたスレッド数の2倍をデフォルトとします。`auto` は必要なスレッド数を大幅に過小評価する可能性があることに留意してください。
`max_threads` はPHP-FPMの [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children) に似ています。主な違いは、FrankenPHPがプロセスではなくスレッドを使用し、必要に応じて異なるワーカースクリプトと「クラシックモード」の間で自動的に処理を割り当てる点です。

## より高いスループットを実現するワーカーモード

[FrankenPHPのワーカーモード](worker.md)を有効にするとパフォーマンスが劇的に向上しますが、
アプリがこのモードと互換性を持つように適応させる必要があります：
ワーカースクリプトを作成し、アプリがメモリリークを起こしていないことを確認する必要があります。

## 本番環境でのmuslの回避：glibcビルドの推奨

公式DockerイメージのAlpine Linuxバリアントおよび提供されているデフォルトのバイナリは、[musl libc](https://musl.libc.org)を使用しています。

PHPは、従来のGNUライブラリの代わりにこの代替Cライブラリを使用すると [遅くなる](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381) ことが知られており、
特にFrankenPHPに必要なZTSモード（スレッドセーフ）でコンパイルされた場合に顕著です。高度にスレッド化された環境では、その差が大きくなる可能性があります。

また、[一部のバグはmuslを使用した場合にのみ発生します](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl)。

本番環境では、適切な最適化レベルでコンパイルされ、glibcにリンクされたFrankenPHPを使用することをお勧めします。

これは、Debian Dockerイメージを使用するか、[メンテナーによる .deb, .rpm, .apk パッケージ](https://pkgs.henderkes.com) を使用するか、あるいは [FrankenPHPをソースからコンパイル](compile.md) することで実現できます。

より軽量または安全なコンテナのために、Alpineよりも [強化されたDebianイメージ](docker.md#イメージの強化) を検討するとよいでしょう。

## FrankenPHPのGoランタイム設定

FrankenPHPはGoで書かれています。

一般的に、Goランタイムは特別な設定を必要としませんが、特定の状況下では、
特定の設定によってパフォーマンスが向上します。

`GODEBUG` 環境変数を `cgocheck=0` に設定することをお勧めします（FrankenPHP Dockerイメージでのデフォルトです）。

FrankenPHPをコンテナ（Docker、Kubernetes、LXC...）で実行し、コンテナに割り当てられたメモリに制限を設けている場合は、
`GOMEMLIMIT` 環境変数を利用可能なメモリ量に設定してください。

詳細については、ランタイムを最大限に活用するために [Goランタイム環境変数のリファレンス](https://pkg.go.dev/runtime#hdr-Environment_Variables) をお読みください。

## `file_server`

デフォルトでは、`php_server` ディレクティブはルートディレクトリに保存されている静的ファイル（アセット）を配信するために
ファイルサーバーを自動的に設定します。

この機能は便利ですが、コストがかかります。
無効にするには、次の設定を使用します：

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

静的ファイルやPHPファイルに加えて、`php_server` はアプリケーションのインデックスファイルおよび
ディレクトリインデックスファイル（`/path/` -> `/path/index.php`）の配信も試みます。ディレクトリインデックスが不要な場合は、
次のように `try_files` を明示的に定義して無効にできます：

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # ここで root を明示的に追加すると、キャッシュの効率が向上します
}
```

これにより、不要なファイル操作の回数を大幅に削減できます（ワーカーモードのSymfonyアプリで、リクエストあたりのCPU時間が約6%減少）。
前の設定のワーカー版は次のようになります：

```caddyfile
route {
    php_server { # ファイルサーバーが全く不要な場合は "php_server" の代わりに "php" を使用します
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # すべてのリクエストを直接ワーカーに送信します
        }
    }
}
```

ファイルシステムへの不要な操作を完全にゼロにする別のアプローチとして、`php` ディレクティブを使用し、パスによって静的ファイルとPHPを分離する方法があります。このアプローチは、アプリケーション全体が1つのエントリーファイルによって処理される場合にうまく機能します。
`/assets` フォルダの背後で静的ファイルを配信する [設定](config.md#caddyfileの設定) の例は次のようになります：

```caddyfile
# Caddyfile: 静的アセットとPHPリクエストを分割してファイルシステムの検索をスキップする
route {
    @assets {
        path /assets/*
    }

    # /assets 以下のすべてはファイルサーバーによって処理される
    file_server @assets {
        root /root/to/your/app
    }

    # /assets にないすべてはインデックスまたはワーカーのPHPファイルによって処理される
    rewrite index.php
    php {
        root /root/to/your/app # ここで root を明示的に追加すると、キャッシュの効率が向上します
    }
}
```

## ホットパスでのCaddyfileプレースホルダーの回避

`root` および `env` ディレクティブで [プレースホルダー](https://caddyserver.com/docs/conventions#placeholders) を使用できます。
ただし、これによりこれらの値をキャッシュできなくなり、大幅なパフォーマンスコストが発生します。

可能であれば、これらのディレクティブでのプレースホルダーの使用は避けてください。

## `resolve_root_symlink`

デフォルトでは、ドキュメントルートがシンボリックリンクである場合、FrankenPHPによって自動的に解決されます（これはPHPが正しく動作するために必要です）。
ドキュメントルートがシンボリックリンクでない場合は、この機能を無効にできます。

```caddyfile
php_server {
    resolve_root_symlink false
}
```

`root` ディレクティブに [プレースホルダー](https://caddyserver.com/docs/conventions#placeholders) が含まれている場合、これによりパフォーマンスが向上します。
それ以外の場合のゲインはごくわずかです。

## FrankenPHPのログパフォーマンス

ログ記録はもちろん非常に有用ですが、定義上、
I/O操作とメモリ割り当てを伴うため、パフォーマンスが大幅に低下します。
[ログレベルを正しく設定](https://caddyserver.com/docs/caddyfile/options#log)し、
必要なものだけをログに記録するようにしてください。

## FrankenPHPのPHPパフォーマンスチューニング

FrankenPHPは公式のPHPインタープリターを使用しています。
通常のPHP関連のパフォーマンス最適化はすべてFrankenPHPにも適用されます。

特に以下の点を確認してください：

- [OPcache](https://www.php.net/manual/book.opcache.php) がインストールされ、有効化され、適切に設定されていること
- [Composerのオートローダー最適化](https://getcomposer.org/doc/articles/autoloader-optimization.md)を有効にすること
- アプリケーションのニーズに対して `realpath` キャッシュが十分に大きいこと
- [プリロード](https://www.php.net/manual/opcache.preloading.php)を使用すること

詳細については、[Symfonyのパフォーマンスチューニングドキュメント](https://symfony.com/doc/current/performance.html)をお読みください
（Symfonyを使用していなくても、ほとんどのヒントが役立ちます）。

### OPcache

OPcacheのデフォルトの制限値は、小規模なアプリケーションを想定しています。
フレームワークベースのアプリケーションを本番環境で実行する場合は、制限値を引き上げてください：

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.memory_consumption 256
			opcache.interned_strings_buffer 64
			opcache.max_accelerated_files 32531
			opcache.validate_timestamps 0
		}
	}
}
```

`opcache.validate_timestamps` を `0` に設定すると、PHPはスクリプトが変更されたかどうかを一切確認しません。
設定のリロードやワーカーの再起動ではキャッシュされたスクリプトが残るため、デプロイのたびにFrankenPHPプロセスを再起動してください。

### JIT

PHPに付属する[JITコンパイラ](https://www.php.net/manual/opcache.configuration.php#ini.opcache.jit)は、デフォルトで無効になっています。
トレーシングJITを有効にすると、特にワーカーモードで、ほとんどのアプリケーションが高速化します：

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.jit tracing
		}
	}
}
```

LinuxとPHP 8.6で測定した、リクエストあたりのCPU時間：

| アプリケーション | クラシックモード | ワーカーモード         |
| ---------------- | ---------------- | ---------------------- |
| Symfony          | -5%              | -10%～-15%             |
| Laravel          | -6%              | -7%～-13%（Octane）    |

JITは、コンパイル済みコードをデフォルトで64 MBのバッファ（`opcache.jit_buffer_size`）に格納します。
`opcache_get_status()['jit']['buffer_free']` が `0` になると、JITは新しいコードのコンパイルを停止します。その場合はバッファサイズを引き上げてください。

JITでクラッシュが発生する場合は、`opcache.jit disable` で無効にし、[バグを報告](https://github.com/php/php-src/issues)してください。

## 正規形のHTTPヘッダー名の使用

FrankenPHPは、レスポンスヘッダーをGoの正規形で保存します。
先頭の文字とハイフンに続く文字は大文字、それ以外は小文字になります（`Content-Type`、`X-Request-Id`）。
`header()` や、Symfonyの `$response->headers->set()` などフレームワークを通じて設定されたヘッダー名が小文字の場合、
Goはレスポンスごとに正規形のコピーをメモリに割り当てます。

```php
header('x-request-id: '.$id); // レスポンスごとに "X-Request-Id" へコピーされる
header('X-Request-Id: '.$id); // そのまま使用される
```

小文字の名前1つにつき、レスポンスごとに約15ナノ秒と小さなメモリ割り当て1回のコストがかかります。
効果は小さいものの、代償はありません。ヘッダー名は大文字と小文字を区別せず、PHP-FPMを使用するApacheとNGINXはどちらの表記も同じように扱います。

`ETag` や `WWW-Authenticate` など、頭字語を含む名前は通常の表記のままにしてください。

## 低速なエンドポイントのためのFrankenPHPスレッドプールの分割

高負荷時に不安定になったり、応答に常に10秒以上かかったりするAPIのような、低速な外部サービスとアプリケーションが対話することはよくあります。
そのような場合、専用の「低速」プールを持つようにスレッドプールを分割すると効果的です。
これにより、低速なエンドポイントがサーバーのリソース/スレッドをすべて消費するのを防ぎ、コネクションプールと同様に、低速なエンドポイントに向かうリクエストの同時実行数を制限できます。

```caddyfile
# Caddyfile: 低速なエンドポイント専用のFrankenPHPスレッドプール
example.com {
    php_server {
        root /app/public # アプリケーションのルート
        worker index.php {
            match /slow-endpoint/* # パスが /slow-endpoint/* のすべてのリクエストはこのスレッドプールによって処理される
            num 1 # /slow-endpoint/* に一致するリクエストに対する最小1スレッド
            max_threads 20 # 必要に応じて、/slow-endpoint/* に一致するリクエストに対して最大20スレッドを許可する
        }
        worker index.php {
            match * # その他のすべてのリクエストは個別に処理される
            num 1 # 低速なエンドポイントがハングし始めても、他のリクエストに対する最小1スレッド
            max_threads 20 # 必要に応じて、他のリクエストに対して最大20スレッドを許可する
        }
    }
}
```

一般的に、メッセージキューなどの関連メカニズムを使用して、非常に低速なエンドポイントを非同期で処理することも推奨されます。
