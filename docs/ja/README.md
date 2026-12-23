# FrankenPHP: PHPのためのモダンなアプリケーションサーバー

<h1 align="center"><a href="https://frankenphp.dev"><img src="../../frankenphp.png" alt="FrankenPHP" width="600"></a></h1>

FrankenPHPは、[Caddy](https://caddyserver.com/) Webサーバーをベースに構築された、PHPのためのモダンなアプリケーションサーバーです。

FrankenPHPは、[_Early Hints_](https://frankenphp.dev/docs/early-hints/)、[ワーカーモード](https://frankenphp.dev/docs/worker/)、[リアルタイム機能](https://frankenphp.dev/docs/mercure/)、[ホットリロード](https://frankenphp.dev/docs/hot-reload/)、自動HTTPS、HTTP/2、HTTP/3などの驚異的な機能により、あなたのPHPアプリに強力な力を与えます。

FrankenPHPはあらゆるPHPアプリと連携し、ワーカーモードの公式統合によってLaravelやSymfonyプロジェクトをこれまで以上に高速化します。

また、FrankenPHPはスタンドアロンのGoライブラリとしても利用可能で、`net/http`を使って任意のアプリにPHPを埋め込むことができます。

[**詳しくは** _frankenphp.dev_](https://frankenphp.dev)と、このスライド資料もご参照ください：

<a href="https://dunglas.dev/2022/10/frankenphp-the-modern-php-app-server-written-in-go/"><img src="https://dunglas.dev/wp-content/uploads/2022/10/frankenphp.png" alt="Slides" width="600"></a>

## はじめに

### インストールスクリプト

LinuxとmacOSでは、以下のコマンドをターミナルに貼り付けると、環境に合ったバージョンが自動的にインストールされます：

```console
curl https://frankenphp.dev/install.sh | sh
```

Windowsでは、PowerShellで以下を実行してください：

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

### スタンドアロンバイナリ

[PHP 8.5](https://www.php.net/releases/8.5/)を含むLinux、macOS（Apple Silicon）、Windows用のFrankenPHPバイナリを提供しています。

Linux用バイナリは静的にリンクされているため、依存関係をインストールすることなく、あらゆるLinuxディストリビューションで使用できます。macOS用バイナリも自己完結型です。
これらには、よく使われるPHP拡張のほとんどが含まれています。
Windows用アーカイブには、Windows用の公式PHPバイナリが含まれています。

[FrankenPHPをダウンロード](https://github.com/php/frankenphp/releases)

最新リリースのバイナリは、PHPのセキュリティ修正を取り込むために毎日再ビルドされます。[バイナリの検証と固定の方法](https://frankenphp.dev/docs/production/#スタンドアロンバイナリの更新)をご覧ください。

### rpm パッケージ

メンテナーが `dnf` を使用するすべてのシステム向けに rpm パッケージを提供しています。インストール方法：

```console
sudo dnf install https://rpm.henderkes.com/static-php-1-0.noarch.rpm
sudo dnf module enable php-zts:static-8.5 # 8.2-8.5 利用可能
sudo dnf install frankenphp
```

**拡張のインストール：** `sudo dnf install php-zts-<extension>`

デフォルトで提供されていない拡張については [PIE](https://github.com/php/pie) を使用してください：

```console
sudo dnf install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### deb パッケージ

メンテナーが `apt` を使用するすべてのシステム向けに deb パッケージを提供しています。インストール方法：

```console
VERSION=85 # 82-85 利用可能
sudo curl https://pkg.henderkes.com/api/packages/${VERSION}/debian/repository.key -o /etc/apt/keyrings/static-php${VERSION}.asc
echo "deb [signed-by=/etc/apt/keyrings/static-php${VERSION}.asc] https://pkg.henderkes.com/api/packages/${VERSION}/debian php-zts main" | sudo tee -a /etc/apt/sources.list.d/static-php${VERSION}.list
sudo apt update
sudo apt install frankenphp
```

**拡張のインストール：** `sudo apt install php-zts-<extension>`

デフォルトで提供されていない拡張については [PIE](https://github.com/php/pie) を使用してください：

```console
sudo apt install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### apk パッケージ

メンテナーが `apk` を使用するすべてのシステム向けに apk パッケージを提供しています。インストール方法：

```console
VERSION=85 # 82-85 利用可能
echo "https://pkg.henderkes.com/api/packages/${VERSION}/alpine/main/php-zts" | sudo tee -a /etc/apk/repositories
KEYFILE=$(curl -sJOw '%{filename_effective}' https://pkg.henderkes.com/api/packages/${VERSION}/alpine/key)
sudo mv ${KEYFILE} /etc/apk/keys/ &&
sudo apk update &&
sudo apk add frankenphp
```

**拡張のインストール：** `sudo apk add php-zts-<extension>`

デフォルトで提供されていない拡張については [PIE](https://github.com/php/pie) を使用してください：

```console
sudo apk add pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Homebrew

FrankenPHPはmacOSおよびLinux向けに[Homebrew](https://brew.sh)パッケージとしても利用可能です。

```console
brew install dunglas/frankenphp/frankenphp
```

**拡張のインストール：** [PIE](https://github.com/php/pie) を使用してください。

### 使い方

現在のディレクトリのコンテンツを配信するには、以下を実行してください：

```console
frankenphp php-server
```

コマンドラインスクリプトも実行できます：

```console
frankenphp php-cli /path/to/your/script.php
```

deb / rpm パッケージの場合は、systemd サービスを起動することもできます：

```console
sudo systemctl start frankenphp
```

### Docker

また、[Dockerイメージ](https://frankenphp.dev/docs/docker/)も利用可能です：

```console
docker run -v .:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

ブラウザで`https://localhost`にアクセスして、FrankenPHPをお楽しみください！

> [!TIP]
>
> `https://127.0.0.1`ではなく、`https://localhost`を使用して、自己署名証明書を受け入れてください。
> 使用するドメインを変更したい場合は、[`SERVER_NAME` 環境変数](config.md#環境変数)を設定してください。

## ドキュメント

- [クラシックモード](https://frankenphp.dev/docs/classic/)
- [ワーカーモード](https://frankenphp.dev/docs/worker/)
- [Nginx/PHP-FPMからの移行](https://frankenphp.dev/docs/migrate/)
- [Early Hintsサポート（103 HTTPステータスコード）](https://frankenphp.dev/docs/early-hints/)
- [リアルタイム](https://frankenphp.dev/docs/mercure/)
- [ロギング](https://frankenphp.dev/docs/logging/)
- [ホットリロード](https://frankenphp.dev/docs/hot-reload/)
- [大きな静的ファイルの効率的な提供](https://frankenphp.dev/docs/x-sendfile/)
- [設定](https://frankenphp.dev/docs/config/)
- [GoでPHP拡張モジュールを作成する](https://frankenphp.dev/docs/extensions/)
- [Dockerイメージ](https://frankenphp.dev/docs/docker/)
- [本番環境でのデプロイ](https://frankenphp.dev/docs/production/)
- [パフォーマンス最適化](https://frankenphp.dev/docs/performance/)
- [**スタンドアロン**、自己実行可能なPHPアプリの作成](https://frankenphp.dev/docs/embed/)
- [静的バイナリの作成](https://frankenphp.dev/docs/static/)
- [ソースからのコンパイル](https://frankenphp.dev/docs/compile/)
- [オブザーバビリティ](https://frankenphp.dev/docs/observability/)
- [WordPress統合](https://frankenphp.dev/docs/wordpress/)
- [Symfony統合](https://frankenphp.dev/docs/symfony/)
- [Laravel統合](https://frankenphp.dev/docs/laravel/)
- [Yii3統合](https://frankenphp.dev/docs/yii3/)
- [既知の問題](https://frankenphp.dev/docs/known-issues/)
- [デモアプリ（Symfony）とベンチマーク](https://github.com/dunglas/frankenphp-demo)
- [Goライブラリとして使用する](https://frankenphp.dev/docs/library/)
- [Goライブラリドキュメント](https://pkg.go.dev/github.com/dunglas/frankenphp)
- [コントリビューションとデバッグ](https://frankenphp.dev/docs/contributing/)
- [内部構造（アーキテクチャの概要）](internals.md)

## 例とスケルトン

- [Symfony](https://frankenphp.dev/docs/symfony/)
- [API Platform](https://api-platform.com/docs/symfony)
- [Laravel](https://frankenphp.dev/docs/laravel/)
- [Yii3](https://frankenphp.dev/docs/yii3/)
- [Sulu](https://sulu.io/blog/running-sulu-with-frankenphp)
- [WordPress](https://github.com/StephenMiracle/frankenwp)
- [Drupal](https://github.com/dunglas/frankenphp-drupal)
- [Joomla](https://github.com/alexandreelise/frankenphp-joomla)
- [TYPO3](https://github.com/ochorocho/franken-typo3)
- [Magento2](https://github.com/ekino/frankenphp-magento2)
- [WoltLab Suite](https://github.com/SoftCreatRMedia/frankenphp-woltlab-suite)
