---
title: Caddyfile、php.ini、環境変数によるFrankenPHPの設定
description: Caddyfile、JSON、または環境変数を使用してFrankenPHPとCaddyを設定します。PHPランタイムのチューニング、ワーカーモード、ファイルの監視、モジュールオプションが含まれます。
---

# 設定

FrankenPHP、Caddy、そして[Mercure](mercure.md)や[Vulcain](https://vulcain.rocks)モジュールは、[Caddyでサポートされる形式](https://caddyserver.com/docs/getting-started#your-first-config)を使用して設定できます。

最も一般的な形式は`Caddyfile`で、シンプルで人間が読めるテキスト形式です。
デフォルトでは、FrankenPHPは現在のディレクトリにある`Caddyfile`を探します。
`-c`または`--config`オプションでカスタムパスを指定できます。

PHPアプリケーションを配信するための最小限の`Caddyfile`を以下に示します：

```caddyfile
# レスポンスするホスト名
localhost

# オプションで、ファイルを配信するディレクトリ。指定しない場合は現在のディレクトリがデフォルト
#root public/
php_server
```

より多くの機能を有効にし、便利な環境変数を提供するより高度な`Caddyfile`は、[FrankenPHPリポジトリ](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile)およびDockerイメージに同梱されています。

PHP自体は、[`php.ini` ファイルを使用](https://www.php.net/manual/configuration.file.php)して設定できます。

インストール方法に応じて、FrankenPHPとPHPインタープリターは以下の場所に記載された設定ファイルを探します。

## Docker

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: メインの設定ファイル
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: 自動的にロードされる追加の設定ファイル

PHP:

- `php.ini`: `/usr/local/etc/php/php.ini`（デフォルトでは`php.ini`は含まれていません）
- 追加の設定ファイル: `/usr/local/etc/php/conf.d/*.ini`
- PHP拡張モジュール: `/usr/local/lib/php/extensions/no-debug-zts-<YYYYMMDD>/`
- PHPプロジェクトが提供する公式テンプレートをコピーすることを推奨します：

```dockerfile
FROM dunglas/frankenphp

# 本番環境用:
RUN cp $PHP_INI_DIR/php.ini-production $PHP_INI_DIR/php.ini

# または開発環境用:
RUN cp $PHP_INI_DIR/php.ini-development $PHP_INI_DIR/php.ini
```

## RPMおよびDebianパッケージ

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: メインの設定ファイル
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: 自動的にロードされる追加の設定ファイル

PHP:

- `php.ini`: `/etc/php-zts/php.ini`（本番環境向けのプリセットの`php.ini`ファイルがデフォルトで提供されます）
- 追加の設定ファイル: `/etc/php-zts/conf.d/*.ini`

## 静的バイナリ

FrankenPHP:

- 現在の作業ディレクトリ: `Caddyfile`

PHP:

- `php.ini`: `frankenphp run`または`frankenphp php-server`が実行されるディレクトリ、次に`/etc/frankenphp/php.ini`
- 追加の設定ファイル: `/etc/frankenphp/php.d/*.ini`
- PHP拡張モジュール: ロードできません、バイナリ自体にバンドルする必要があります
- [PHPソース](https://github.com/php/php-src/)で提供される`php.ini-production`または`php.ini-development`のいずれかをコピーしてください。

## Caddyfileの設定

`php_server`または`php`の[HTTPディレクティブ](https://caddyserver.com/docs/caddyfile/concepts#directives)は、サイトブロック内で使用してPHPアプリを配信できます。

最小構成の例：

```caddyfile
localhost {
	# 圧縮を有効化（オプション）
	encode zstd br gzip
	# 現在のディレクトリ内のPHPファイルを実行し、アセットを配信
	php_server
}
```

FrankenPHPは、`frankenphp`の[グローバルオプション](https://caddyserver.com/docs/caddyfile/concepts#global-options)を使用して明示的に設定することもできます：

```caddyfile
{
	frankenphp {
		num_threads <num_threads> # ワーカーが処理しないリクエスト用に開始するPHPスレッド数を設定します。ワーカーのスレッドはこれに追加されます。デフォルト: ワーカーがスレッドを確保した後、利用可能なCPU数の2倍から残った分、最低1つ。
		max_threads <num_threads> # ワーカーを含め、同時に実行できるPHPスレッドの最大数を制限します。デフォルト: 起動時に開始されたスレッド数。'auto'に設定可能。
		max_wait_time <duration> # リクエストがタイムアウトする前にPHPのスレッドが空くのを待つ最大時間を設定します。デフォルト: 無効。
		max_idle_time <duration> # 自動スケーリングされたスレッドが非アクティブ化されるまでにアイドル状態である最大時間を設定します。デフォルト: 5s。
		max_requests <num> # (実験的) PHPスレッドが再起動されるまでに処理するリクエストの最大数を設定します。メモリリークの軽減に役立ちます。通常スレッドとワーカースレッドの両方に適用されます。デフォルト: 0 (無制限)。
		php_ini <key> <value> # php.iniのディレクティブを設定します。複数のディレクティブを設定するために何度でも使用できます。
		worker {
			file <path> # ワーカースクリプトのパスを設定します。
			num <num> # 開始するPHPスレッド数を設定します。デフォルト: 利用可能なCPU数の2倍。
			env <key> <value> # 追加の環境変数を指定された値に設定します。複数の環境変数に対して複数回指定できます。
			watch <path> # ファイル変更を監視するパスを設定します。複数のパスに対して複数回指定できます。
			name <name> # ワーカーの名前を設定します。ログとメトリクスで使用されます。デフォルト: ワーカーファイルの絶対パス
			max_consecutive_failures <num> # workerが不健全とみなされるまでの、連続失敗の最大回数を設定します。 -1 はワーカーを常に再起動することを意味します。デフォルト: 6。
		}
	}
}

# ...
```

代わりに、`worker`オプションのワンライナー形式を使用することもできます：

```caddyfile
{
	frankenphp {
		worker <file> <num>
	}
}

# ...
```

同じサーバーで複数のアプリを提供する場合は、複数のワーカーを定義することもできます：

```caddyfile
app.example.com {
    root /path/to/app/public
	php_server {
		root /path/to/app/public # キャッシュ効率を高める
		worker index.php <num>
	}
}

other.example.com {
    root /path/to/other/public
	php_server {
		root /path/to/other/public
		worker index.php <num>
	}
}

# ...
```

通常は`php_server`ディレクティブを使えば十分ですが、
より細かい制御が必要な場合は、より低レベルの`php`ディレクティブを使用できます。
`php`ディレクティブは、対象がPHPファイルかどうかを確認せず、すべての入力をPHPに渡します。
詳しくは[パフォーマンスページ](performance.md#try_files)をお読みください。
`split_path`拡張子のいずれもパスに含まれていないリクエストは、ワーカーが処理しない限り404となります。

`php_server`ディレクティブの使用は、以下の設定と同等です：

```caddyfile
route {
	# ディレクトリへのリクエストに末尾スラッシュを追加
	@canonicalPath {
		file {path}/index.php
		not path */
	}
	redir @canonicalPath ./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query} 308
	# 要求されたファイルが存在しない場合は、indexファイルを試行
	@indexFiles file {
		try_files {path} {path}/index.php index.php
		split_path .php
	}
	rewrite @indexFiles {http.matchers.file.relative}
	# FrankenPHP!
	@phpFiles path *.php
	php @phpFiles
	file_server
}
```

`php_server`と`php`ディレクティブには以下のオプションがあります：

```caddyfile
php_server [<matcher>] {
	root <directory> # サイトのルートフォルダを設定します。デフォルト: `root`ディレクティブ。
	split_path <delim...> # URIを2つの部分に分割するための部分文字列を設定します。最初にマッチする部分文字列がURIから「パス情報」を分割するために使用されます。最初の部分はマッチする部分文字列で接尾辞が付けられ、実際のリソース（CGIスクリプト）名とみなされます。2番目の部分はスクリプトが使用する PATH_INFO に設定されます。デフォルト: `.php`
	resolve_root_symlink false # シンボリックリンクが存在する場合`root`ディレクトリをシンボリックリンクの評価によって実際の値に解決することを無効にします（デフォルトで有効）。
	name <name> # このサーバーの名前を設定します。ワーカー、メトリクス、ログの紐付けに使用されます。デフォルト: 囲んでいるルートの最初のホストマッチャー、または最初のリスナーアドレス。
	env <key> <value> # 追加の環境変数を指定された値に設定します。複数の環境変数に対して複数回指定できます。
	file_server off # 組み込みのfile_serverディレクティブを無効にします。
	file_server { # 組み込みのfile_serverディレクティブを設定します。rootを除くすべてのfile_serverオプションを受け付けます（例: `precompressed zstd br gzip`）。
		<options...>
	}
	request_body_timeout <duration> # リクエストボディの読み取りにアイドルタイムアウトを設定します。停滞した（低速なPOST）クライアントは408で切断され、スクリプトが不完全なボディで実行されることはありません。安定して進むアップロードは、サイズを問わず成功します。デフォルト: 60s。0に設定すると無効になります。
	worker { # このサーバー固有のワーカーを作成します。複数のワーカーに対して複数回指定できます。
		file <path> # ワーカースクリプトへのパスを設定します。php_serverのルートからの相対パスも使用できます。
		num <num> # 起動するPHPスレッド数を設定します。デフォルトは利用可能なCPU数の2倍です。
		name <name> # ログとメトリクスで使用されるワーカーの名前を設定します。デフォルト: ワーカーファイルの絶対パス。名前が既に使用されている場合は、番号が接尾辞として追加されます。
		watch <path> # ファイルの変更を監視するパスを設定します。複数のパスに対して複数回指定できます。
		env <key> <value> # 追加の環境変数を指定された値に設定します。複数の環境変数に対して複数回指定できます。このワーカーの環境変数もphp_serverの親から継承されますが、ここで上書きすることもできます。
		match <path> # ワーカーをパスパターンにマッチさせます。try_filesを上書きし、php_serverディレクティブでのみ使用できます。
	}
	worker <other_file> <num> # グローバルfrankenphpブロックのような短縮形式も使用できます。
}
```

### ファイルの変更監視

ワーカーはアプリケーションを一度だけ起動してメモリに保持するため、
PHPファイルに変更を加えても即座には反映されません。

代わりに、`watch`ディレクティブを使用してファイル変更時にワーカーを再起動させることができます。
これは開発環境において有用です。

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch
		}
	}
}
```

この機能は、[ホットリロード](hot-reload.md)と組み合わせてよく使用されます。

`watch`ディレクトリが指定されていない場合、`./**/*.{env,php,twig,yaml,yml}`にフォールバックします。
これは、FrankenPHPプロセスが開始されたディレクトリおよびそのサブディレクトリ内のすべての`.env`、`.php`、`.twig`、`.yaml`、`.yml`ファイルを監視します。
代わりに、[シェルのファイル名パターン](https://pkg.go.dev/path/filepath#Match)を使用して
1つ以上のディレクトリを指定することもできます：

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch /path/to/app # /path/to/app以下すべてのサブディレクトリのファイルを監視
			watch /path/to/app/*.php # /path/to/app内の.phpで終わるファイルを監視
			watch /path/to/app/**/*.php # /path/to/appおよびサブディレクトリのPHPファイルを監視
			watch /path/to/app/**/*.{php,twig} # /path/to/appおよびサブディレクトリ内のPHPとTwigファイルを監視
		}
	}
}
```

- `**` パターンは再帰的な監視を意味します
- ディレクトリは相対パス（FrankenPHPプロセスの開始ディレクトリから）にもできます
- 複数のワーカーが定義されている場合、いずれかのファイルが変更されるとすべてのワーカーが再起動されます
- 実行時に生成されるファイル（ログなど）を監視対象に含めると、意図しないワーカーの再起動を引き起こす可能性があるため注意が必要です

ファイルウォッチャーは[e-dant/watcher](https://github.com/e-dant/watcher)に基づいています。

## パスにワーカーをマッチさせる

従来のPHPアプリケーションでは、スクリプトは常にpublicディレクトリに配置されます。
これはワーカースクリプトにも当てはまり、他のPHPスクリプトと同様に扱われます。
ワーカースクリプトをpublicディレクトリの外に配置したい場合は、`match`ディレクティブを使用して実現できます。

`match`ディレクティブは、`try_files`の最適化された代替手段であり、`php_server`および`php`の中でのみ使用できます。
次の例では、publicディレクトリ内にファイルが存在すればそれを配信し、
存在しなければ、パスパターンに一致するワーカーにリクエストを転送します。

```caddyfile
php_server {
	worker {
		file /path/to/worker.php # ファイルはpublicパス外でも可
		match /api/* # /api/で始まるすべてのリクエストはこのワーカーで処理される
	}
}
```

`match`がリクエストをワーカーにルーティングするとき、`PATH_INFO`と`DOCUMENT_URI`は常に空になります。`SCRIPT_NAME`と`PHP_SELF`は、ワーカースクリプトがドキュメントルート内にある場合はそのスクリプト名を指し、それ以外の場合は空になります。

## リクエスト数によるスレッドの再起動 (実験的)

FrankenPHPは、PHPスレッドが特定のリクエスト数を処理した後、自動的に再起動できます。
スレッドが制限に達すると、すべてのメモリと状態をクリーンアップして完全に再起動されます。
再起動中も他のスレッドはリクエストの処理を継続します。

時間経過とともにメモリが増加していることに気づいた場合、理想的な解決策は、原因となっている拡張機能またはライブラリのメンテナにリークを報告することです。
しかし、修正が制御できないサードパーティに依存する場合、
`max_requests`は本番環境向けの現実的で一時的な回避策として役立ちます：

```caddyfile
{
	frankenphp {
		max_requests 500
	}
}
```

## 環境変数

以下の環境変数を使用することで、`Caddyfile`を直接変更せずにCaddyディレクティブを注入できます：

- `SERVER_NAME`: [待ち受けアドレス](https://caddyserver.com/docs/caddyfile/concepts#addresses)を変更し、指定したホスト名はTLS証明書の生成にも使用されます
- `SERVER_ROOT`: サイトのルートディレクトリを変更します。デフォルトは`public/`
- `CADDY_GLOBAL_OPTIONS`: [グローバルオプション](https://caddyserver.com/docs/caddyfile/options)を注入します
- `FRANKENPHP_CONFIG`: `frankenphp`ディレクティブの下に設定を注入します

FPM や CLI SAPI と同様に、環境変数はデフォルトで`$_SERVER`スーパーグローバルで公開されます。

[`variables_order` PHPディレクティブ](https://www.php.net/manual/ini.core.php#ini.variables-order)の`S`値は、このディレクティブ内での`E`の位置にかかわらず常に`ES`と同等です。

## PHP設定

[追加のPHP設定ファイル](https://www.php.net/manual/configuration.file.php#configuration.file.scan)を読み込むには、
`PHP_INI_SCAN_DIR`環境変数を使用できます。
設定されると、PHPは指定されたディレクトリに存在する`.ini`拡張子を持つすべてのファイルを読み込みます。

また、`Caddyfile`の`php_ini`ディレクティブを使用してPHP設定を変更することもできます：

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M

        # または

        php_ini {
            memory_limit 256M
            max_execution_time 15
        }
    }
}
```

### HTTPSの無効化

デフォルトでは、FrankenPHPは`localhost`を含むすべてのホスト名に対してHTTPSを自動的に有効にします。
HTTPSを無効にしたい場合（例えば開発環境で）、`SERVER_NAME`環境変数を`http://`または`:80`に設定できます。

または、[Caddyのドキュメント](https://caddyserver.com/docs/automatic-https#activation)に記載されている他のすべての方法を使用することもできます。

`localhost`ホスト名の代わりに`127.0.0.1` IPアドレスでHTTPSを使用したい場合は、[既知の問題](known-issues.md#dockerでhttps127001を使用する)セクションを読んでください。

### フルデュプレックス（HTTP/1）

HTTP/1.xを使用する場合、全体のボディが読み取られる前にレスポンスを書き込めるようにするため、
フルデュプレックスモードを有効にすることが望ましい場合があります（例：[Mercure](mercure.md)、WebSocket、Server-Sent Eventsなど）。

これは明示的に有効化する必要がある設定で、`Caddyfile`のグローバルオプションに追加する必要があります：

```caddyfile
{
  servers {
    enable_full_duplex
  }
}
```

> [!CAUTION]
>
> このオプションを有効にすると、フルデュプレックスをサポートしない古いHTTP/1.xクライアントでデッドロックが発生する可能性があります。

これは`CADDY_GLOBAL_OPTIONS`環境設定を使用しても設定できます：

```sh
CADDY_GLOBAL_OPTIONS="servers {
  enable_full_duplex
}"
```

この設定の詳細については、[Caddyドキュメント](https://caddyserver.com/docs/caddyfile/options#enable-full-duplex)をご覧ください。

### リクエストボディサイズ制限

リクエストボディのサイズを制限するには、[`request_body`](https://caddyserver.com/docs/caddyfile/directives/request_body)ディレクティブを使用します：

```caddyfile
request_body {
	max_size 10MB
}
```

より大きなボディを持つリクエストは、`413 Request Entity Too Large`レスポンスを受け取ります。
スクリプトが開始する前にPHPがボディを読み取る場合（フォームやファイルアップロードなどの`Content-Type`を持つ`POST`リクエスト）、スクリプトは実行されません。
スクリプト自身が`php://input`または`request_parse_body()`を通じてボディを読み取る場合、制限に達すると読み取りは`FrankenPHP\RequestBodyTooLargeException`をスローするため、切り詰められたボディが完全なものと誤解されることはありません。

### 不完全なリクエストボディ

ボディ全体を読み取れない場合（ボディの終端より前にクライアントが接続を閉じた、通知された`Content-Length`に達する前にボディが終了した、チャンク形式のボディが終端されていない、HTTP/2またはHTTP/3のストリームがリセットされた、または`request_body_timeout`の期限が切れた）、FrankenPHPは`400 Bad Request`レスポンス、タイムアウト時は`408 Request Timeout`レスポンスでリクエストを拒否します。
スクリプトが開始する前にPHPがボディを読み取る場合、スクリプトは実行されません。
スクリプト自身が`php://input`または`request_parse_body()`を通じてボディを読み取る場合、読み取りは`FrankenPHP\RequestBodyIncompleteException`をスローするため、切り詰められたボディが完全なものと誤解されることはありません。ヘッダーがまだ送信されていない場合、400または408レスポンスがスクリプトの出力を置き換えます。
`FrankenPHP\RequestBodyIncompleteException`と`FrankenPHP\RequestBodyTooLargeException`はどちらも`FrankenPHP\RequestBodyException`を継承しているため、1つの`catch`で両方を処理できます。いずれかがスローされた後、`php://input`は空文字列として読み取られます。

## デバッグモードの有効化

Dockerイメージを使用する場合、`CADDY_GLOBAL_OPTIONS`環境変数に`debug`を設定するとデバッグモードが有効になります：

```console
docker run -v $PWD:/app/public \
    -e CADDY_GLOBAL_OPTIONS=debug \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## シェル補完

FrankenPHPはBash、Zsh、Fish、およびPowerShell用のシェル補完機能を内蔵しています。これにより、すべてのコマンド（`php-server`、`php-cli`、`extension-init`などのカスタムコマンドを含む）とそのフラグのオートコンプリートが可能になります。

### Bash

現在のシェルセッションで補完を読み込むには：

```console
source <(frankenphp completion bash)
```

新しいセッションごとに補完を読み込むには、以下を実行してください：

**Linux:**

```console
frankenphp completion bash > /usr/share/bash-completion/completions/frankenphp
```

**macOS:**

```console
frankenphp completion bash > $(brew --prefix)/share/bash-completion/completions/frankenphp
```

### Zsh

シェル補完がまだ環境で有効になっていない場合は、有効にする必要があります。以下のコマンドを一度実行してください：

```console
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

各セッションで補完を読み込むには、一度実行してください：

```console
frankenphp completion zsh > "${fpath[1]}/_frankenphp"
```

この設定を有効にするには、新しいシェルを起動する必要があります。

### Fish

現在のシェルセッションで補完を読み込むには：

```console
frankenphp completion fish | source
```

新しいセッションごとに補完を読み込むには、一度実行してください：

```console
frankenphp completion fish > ~/.config/fish/completions/frankenphp.fish
```

### PowerShell

現在のシェルセッションで補完を読み込むには：

```powershell
frankenphp completion powershell | Out-String | Invoke-Expression
```

新しいセッションごとに補完を読み込むには、一度実行してください：

```powershell
frankenphp completion powershell | Out-File -FilePath (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")
Add-Content -Path $PROFILE -Value '. (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")'
```

この設定を有効にするには、新しいシェルを起動する必要があります。
