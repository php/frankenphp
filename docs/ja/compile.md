---
title: libphp.so を使用したソースからの FrankenPHP のコンパイル
description: Linux、macOS、FreeBSD、Windows 上でソースから FrankenPHP をビルドし、xcaddy または go build を使用して共有ライブラリとして PHP をリンクし、カスタム Caddy モジュールや拡張機能を追加します。
---

# ソースからのコンパイル

このドキュメントでは、PHPを共有ライブラリとしてロードするFrankenPHPバイナリの作成方法について説明します。
これが推奨される方法です。

または、[完全静的およびほぼ静的なビルド](static.md)を作成することもできます。

> [!NOTE]
>
> Windows上でFrankenPHPをコンパイルするには、[貢献ドキュメントのWindows開発セクション](https://frankenphp.dev/docs/contributing/#windowsでの開発)に従ってください。

## PHPのインストール

FrankenPHPはPHP 8.2以上と互換性があります。

[PHPプロジェクトによってサポートされているPHPバージョン](https://www.php.net/supported-versions.php)およびそれらの最新のパッチリリースのみがサポートされています。PHPは新しいパッチリリースでバグおよびセキュリティ修正を提供します。

### Homebrewを使用する場合（LinuxとMac）

FrankenPHPと互換性のあるlibphpのバージョンをインストールする最も簡単な方法は、[Homebrew PHP](https://github.com/shivammathur/homebrew-php)が提供するZTSパッケージを使用することです。

まず、まだインストールしていない場合は、[Homebrew](https://brew.sh)をインストールしてください。

次に、PHPのZTSバリアント、Brotli（オプション、圧縮サポート用）、watcher（オプション、ファイル変更検出用）をインストールします：

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### PHPをコンパイルする場合

別の方法として、FrankenPHPに必要なオプションを指定して、PHPをソースからコンパイルすることもできます。

まず、[PHPのソース](https://www.php.net/downloads.php)を取得して展開します：

```console
tar xf php-*
cd php-*/
```

次に、プラットフォームに応じて必要なオプションを指定して `configure` スクリプトを実行します。
以下の `./configure` フラグは必須ですが、例えば拡張機能や追加機能をコンパイルするために他のフラグを追加することもできます。

#### Linux と FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

[Homebrew](https://brew.sh/) パッケージマネージャーを使用して、必須およびオプションの依存関係をインストールします：

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

その後、configureスクリプトを実行します：

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### PHPのコンパイル

最後に、PHPをコンパイルしてインストールします：

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## オプション依存関係のインストール

FrankenPHPの一部の機能は、インストールが必要なオプションのシステム依存関係に依存しています。
または、Goコンパイラにビルドタグを渡すことで、これらの機能を無効にすることもできます。

| 機能                           | 依存関係                                                                                                   | 無効にするためのビルドタグ |
| ------------------------------ | ---------------------------------------------------------------------------------------------------------- | -------------------------- |
| Brotli圧縮                     | [Brotli](https://github.com/google/brotli)                                                                 | nobrotli                   |
| ファイル変更時のワーカー再起動 | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                      | nowatcher                  |
| [Mercure](mercure.md)          | [Mercure Goライブラリ](https://pkg.go.dev/github.com/dunglas/mercure) (自動的にインストールされます、AGPLライセンス) | nomercure                  |

## Goアプリのコンパイル

これで、最終的なバイナリをビルドできるようになりました。

### xcaddyを使う場合

推奨される方法は、[xcaddy](https://github.com/caddyserver/xcaddy)を使用してFrankenPHPをコンパイルすることです。
`xcaddy`を使用すると、[カスタムCaddyモジュール](https://caddyserver.com/docs/modules/)やFrankenPHP拡張機能も簡単に追加できます：

```console
CGO_ENABLED=1 \
XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
CGO_CFLAGS=$(php-config --includes) \
CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
xcaddy build \
    --output frankenphp \
    --with github.com/dunglas/frankenphp/caddy \
    --with github.com/dunglas/mercure/caddy \
    --with github.com/dunglas/vulcain/caddy \
    --with github.com/dunglas/caddy-cbrotli
    # 追加のCaddyモジュールとFrankenPHP拡張機能をここに追加します
    # オプションで、自身のfrankenphpソースからコンパイルしたい場合:
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

Brotliなしでビルドするには、`nobrotli` を `XCADDY_GO_BUILD_FLAGS` に追加し、上記のコマンドから `--with github.com/dunglas/caddy-cbrotli` を削除します。
ビルドタグはFrankenPHPのBrotliサポートを無効にしますが、明示的に含まれているCaddyモジュールは削除しません。
`caddy-cbrotli` モジュールを保持している場合は、`nobrotli` を指定した場合でもBrotliライブラリが必要です。

> [!TIP]
>
> musl libc（Alpine Linuxのデフォルト）とSymfonyを使用している場合、
> デフォルトのスタックサイズを増やす必要があるかもしれません。
> そうしないと、`PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression` のようなエラーが発生する可能性があります。
>
> これを行うには、`XCADDY_GO_BUILD_FLAGS` 環境変数を次のように変更します
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> （アプリの要件に合わせてスタックサイズの値を変更してください）。

### xcaddyを使用しない場合

代替として、`xcaddy`を使用せず、`go` コマンドを直接使用してFrankenPHPをコンパイルすることも可能です：

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

Brotliなしでビルドするには、上記の `-tags` リストに `nobrotli` を追加します。
これにより、バンドルされているコマンドによってインポートされるBrotli Caddyモジュールも除外されるため、Brotliライブラリは不要になります。
