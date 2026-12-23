---
title: FrankenPHPをGoライブラリとして使用する
description: FrankenPHPライブラリを使用して任意のGoプログラムにPHPを埋め込み、net/http経由でPHPスクリプトを配信し、ワーカーのスコープをサーバーインスタンスに限定します。
---

# FrankenPHPをGoライブラリとして使用する

FrankenPHPはCaddyモジュールであるだけでなく、任意のGoプログラムにライブラリとして埋め込み、`net/http`でPHPスクリプトを実行することもできます。

コンパイル要件は[FrankenPHPをソースからビルドする](compile.md)場合と同じです。embed SAPIとZTSを有効にしてビルドしたPHPと、それに対応するCGOフラグが必要です。

## はじめに

`Server`を作成し、FrankenPHPの初期化時に登録して、`http.Handler`として使用します。

最小限の例については、[https://pkg.go.dev](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP)を参照してください

`NewServer()`は、ドキュメントルートに続けて次のオプションを受け取ります：

- `WithServerName()`：ワーカー、メトリクス、ログをサーバーに紐付けるための人間が読める名前（登録時のデフォルトは`server_<idx>`）
- `WithServerSplitPath()`：パスを分割するサフィックス（デフォルトは`[".php"]`）
- `WithServerEnv()`：すべてのリクエストで利用できる環境変数
- `WithServerLogger()`：使用する`*slog.Logger`（デフォルトはグローバルロガー）

`Init()`はPHPランタイムを起動します。リクエストを処理する前に、必ず1回だけ呼び出す必要があります。`Shutdown()`はランタイムを停止します。`Validate()`は同じオプションを受け取り、何も起動せずに、`Init()`がそれらを受け付けるかどうかを報告します。`Init()`が宣言エラーを報告するのは以前のランタイムがなくなった後なので、実行中の設定を置き換えるホストは、現在の設定を停止する前に`Validate()`を呼び出すべきです。`Init()`の前または`Shutdown()`の後に`Server.ServeHTTP()`を呼び出すと、`ErrNotRunning`が返されます。設定をリロードする場合などに、`Shutdown()`の後で同じ`*Server`を再び`Init()`に渡すことができます。

## 複数のサーバー

それぞれ独自のドキュメントルート、環境、ロガーを持つ複数のサーバーを同時に登録できます。これは、Caddyfileで複数の`php_server`ブロックを使用する場合と同じです：

```go
// 別々のドキュメントルートを持つ2つのサーバーを登録する
api, _ := frankenphp.NewServer("api/public/")
admin, _ := frankenphp.NewServer("admin/public/")

err := frankenphp.Init(
	frankenphp.WithServer(api),
	frankenphp.WithServer(admin),
)
```

`api.ServeHTTP()`を通じて処理されるリクエストからは、そのサーバーの設定（および後述のワーカー）のみが見えます。

## ワーカー

[ワーカースクリプト](worker.md)は`WithWorkers()`で宣言します。`WithWorkerServerScope()`を使用すると、ワーカーのスコープをサーバーに限定でき、そのサーバーインスタンスが処理するリクエストのみがワーカーに到達します。リクエストは、スクリプトパス、または`WithWorkerMatcher()`で登録したカスタムマッチャーによって照合されます：

```go
// ワーカーのスコープをサーバーに限定する
server, _ := frankenphp.NewServer("public/")

err := frankenphp.Init(
	frankenphp.WithServer(server),
	frankenphp.WithWorkers("app", "public/index.php", 4,
		frankenphp.WithWorkerServerScope(server),
	),
	frankenphp.WithWorkers("api", "public/api.php", 2,
		frankenphp.WithWorkerServerScope(server),
		frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/api/")
		}),
	),
)
```

サーバースコープなしで宣言されたワーカーはグローバルになり、すべてのサーバーでファイルパスによって照合されます。グローバルワーカーには照合対象となるリクエストの集合がないため、`WithWorkerMatcher()`とグローバルワーカーの組み合わせは設定エラーとなり、`Init()`によって拒否されます。

## リクエストごとのオプション

`Server.ServeHTTP()`は、単一のリクエストに対してサーバーの設定を上書きする`RequestOption`を受け付けます。例えば、`WithRequestDocumentRoot()`、`WithRequestSplitPath()`、`WithRequestEnv()`、`WithRequestLogger()`などです。

## Server API導入前との互換性

パッケージレベルの`frankenphp.ServeHTTP()`関数は、サーバーを登録しなくても引き続き動作します。`frankenphp.NewRequestWithContext()`で準備したリクエストは、グローバル設定を持つ内部のフォールバックサーバーで実行されます。新しいコードでは、明示的な`Server`インスタンスを優先してください。
