---
title: 本番環境へのFrankenPHPのデプロイ
description: FrankenPHPとDocker Composeを使用して、PHPアプリケーションを単一のLinuxサーバーの本番環境にデプロイします。TLS、リバースプロキシ、複数ノード構成、Windowsでのネイティブ実行も扱います。
---

# 本番環境でのデプロイ

このチュートリアルでは、Docker Composeを使用して単一サーバーにPHPアプリケーションをデプロイする方法を学びます。

Symfonyを使用している場合は、FrankenPHPを使用しているSymfony Dockerプロジェクトの「[本番環境へのデプロイ](https://github.com/dunglas/symfony-docker/blob/main/docs/production.md)」ドキュメントを参照してください。

API Platform（FrankenPHPも使用）を使用している場合は、[フレームワークのデプロイドキュメント](https://api-platform.com/docs/deployment/)を参照してください。

## アプリの準備

まず、PHPプロジェクトのルートディレクトリに`Dockerfile`を作成します：

```dockerfile
FROM dunglas/frankenphp

# "your-domain-name.example.com" を実際のドメイン名に置き換えてください
ENV SERVER_NAME=your-domain-name.example.com
# HTTPSを無効にしたい場合は、次の値を代わりに使用してください：
#ENV SERVER_NAME=:80

# プロジェクトで "public" ディレクトリをWebルートとして使用していない場合、ここで設定できます:
# ENV SERVER_ROOT=web/

# PHPの本番設定を有効化
RUN mv "$PHP_INI_DIR/php.ini-production" "$PHP_INI_DIR/php.ini"

# プロジェクトのPHPファイルをpublicディレクトリにコピー
COPY . /app/public
# Symfony や Laravel を使用している場合は、代わりにプロジェクト全体をコピーする必要があります：
#COPY . /app
```

より詳細な情報やカスタマイズ方法、PHP拡張モジュールやCaddyモジュールのインストール方法については、
「[カスタムDockerイメージのビルド](docker.md)」を参照してください。

プロジェクトでComposerを使用している場合は、
DockerイメージにComposerを含め、依存関係をインストールしてください。

次に、 `compose.yaml` ファイルを追加します：

```yaml
# compose.yaml
services:
  php:
    image: dunglas/frankenphp
    restart: always
    ports:
      - "80:80" # HTTP
      - "443:443" # HTTPS
      - "443:443/udp" # HTTP/3
    volumes:
      - caddy_data:/data
      - caddy_config:/config

# Caddyの証明書と設定に必要なボリューム
volumes:
  caddy_data:
  caddy_config:
```

> [!NOTE]
>
> 上記の例は本番環境向けです。
> 開発環境では、ボリューム、異なるPHP設定、`SERVER_NAME`環境変数の異なる値を使用したい場合があります。
>
> [Symfony Docker](https://github.com/dunglas/symfony-docker)プロジェクト（FrankenPHPを使用）では、
> マルチステージイメージ、Composer、追加のPHP拡張モジュールなどを活用した、
> より高度な例を見ることができます。

最後に、Gitを使用している場合は、これらのファイルをコミットしてプッシュします。

## サーバーの準備

本番環境にアプリケーションをデプロイするには、サーバーが必要です。
このチュートリアルではDigitalOceanの仮想マシンを使用しますが、他のLinuxサーバーでも同様に動作します。
DockerがインストールされたLinuxサーバーが既にある場合は、[ドメイン名の設定](#ドメイン名の設定)に進んでください。

まだサーバーがない場合は、[このDigitalOceanアフィリエイトリンク](https://m.do.co/c/5d8aabe3ab80)を使用して$200の無料クレジットを取得し、アカウントを作成してください。その後、「Create a Droplet」をクリックします。
次に、「Choose an image」セクションの下の「Marketplace」タブをクリックし、「Docker」という名前のアプリを検索します。
これにより、DockerとDocker Composeの最新バージョンが既にインストールされたUbuntuサーバーがプロビジョニングされます！

テスト目的であれば、最安のプランで十分です。
実際の本番使用では、おそらくニーズに合わせて「general purpose」セクションのプランを選びたいでしょう。

![FrankenPHPをDockerでDigitalOceanにデプロイ](../digitalocean-droplet.png)

他の設定はデフォルトのままにするか、必要に応じて調整も可能です。
SSHキーを追加するかパスワードを作成することを忘れずに行い、「Finalize and create」ボタンをクリックしてください。

次に、Dropletがプロビジョニングされるまで数秒待ちます。
Dropletの準備ができたら、SSHを使用して接続します：

```console
ssh root@<droplet-ip>
```

## ドメイン名の設定

ほとんどの場合、サイトにドメイン名を関連付けたいでしょう。
まだドメイン名を所有していない場合は、レジストラーを通じて購入する必要があります。

次に、サーバーのIPアドレスを指すドメイン名のタイプ`A`のDNSレコードを作成します：

```dns
your-domain-name.example.com.  IN  A     207.154.233.113
```

DigitalOceanのドメインサービス（「Networking」 > 「Domains」）での例：

![DigitalOceanでのDNS設定](../digitalocean-dns.png)

> [!NOTE]
>
> FrankenPHPがデフォルトで使用しているTLS証明書の自動生成サービスLet's Encryptは、IPアドレスの直接使用をサポートしていません。Let's Encryptを使用するにはドメイン名の使用が必須です。

## Docker ComposeによるFrankenPHPのデプロイ

`git clone`や`scp`など、目的に合ったツールを使用してプロジェクトをサーバーにコピーします。
GitHubを使用している場合は、[deploy key](https://docs.github.com/en/free-pro-team@latest/developers/overview/managing-deploy-keys#deploy-keys)の使用を検討してください。
deploy keyは[GitLabでもサポートされています](https://docs.gitlab.com/ee/user/project/deploy_keys/)。

Gitでの例：

```console
git clone git@github.com:<username>/<project-name>.git
```

プロジェクトディレクトリ（`<project-name>`）に移動し、本番モードでアプリを開始します：

```console
docker compose up --wait
```

サーバーが起動し、HTTPS証明書が自動的に生成されます。
`https://your-domain-name.example.com`にアクセスしてお楽しみください！

> [!CAUTION]
>
> Dockerはキャッシュレイヤーを持つ可能性があるため、各デプロイメントで正しいビルドを持っているか確認するか、キャッシュの問題を避けるために`--no-cache`オプションでプロジェクトを再ビルドしてください。

## リバースプロキシの背後で実行する

FrankenPHPがリバースプロキシまたはロードバランサー（例：Nginx、AWS ELB、Google Cloud LB）の背後で実行されている場合、Caddyが受信する`X-Forwarded-*`ヘッダーを信頼するように、Caddyfileで[`trusted_proxies`グローバルオプション](https://caddyserver.com/docs/caddyfile/options#trusted-proxies)を設定する必要があります：

```caddyfile
{
	servers {
		trusted_proxies static <your-IPs>
	}
}
```

`<your-IPs>`を必要に応じてプロキシの実際のIP範囲に置き換えてください。

さらに、PHPフレームワークもプロキシを信頼するように設定する必要があります。
例えば、Symfonyでは[`TRUSTED_PROXIES`環境変数](https://symfony.com/doc/current/deployment/proxies.html)を設定するか、Laravelでは[`trustedproxies`ミドルウェア](https://laravel.com/docs/requests#configuring-trusted-proxies)を設定します。

これらの両方の設定がない場合、`X-Forwarded-For`や`X-Forwarded-Proto`のようなヘッダーは無視され、HTTPS検出の誤りや不正なクライアントIPアドレスなどの問題を引き起こす可能性があります。

## 複数ノードへのデプロイ

複数のマシンクラスターにアプリをデプロイしたい場合は、提供されるComposeファイルと互換性のある[Docker Swarm](https://docs.docker.com/engine/swarm/stack-deploy/)を
使用できます。
Kubernetesでデプロイするには、FrankenPHPを使用する[API Platformで提供されるHelmチャート](https://api-platform.com/docs/deployment/kubernetes/)をご覧ください。

## macOSへのデプロイ

FrankenPHPはmacOS上でもネイティブに動作します。

[Homebrew](https://brew.sh)でインストールします：

```console
brew install dunglas/frankenphp/frankenphp
```

FrankenPHPをバックグラウンドで実行し、起動時に自動的に開始するには、[`brew services`](https://github.com/Homebrew/homebrew-services)を使用します：

```console
brew services start dunglas/frankenphp/frankenphp
```

このサービスは、`$(brew --prefix)/etc/Caddyfile`にある設定ファイルを使用してFrankenPHPを実行します。

## Windowsへのデプロイ

FrankenPHPはWindows上でネイティブに動作し、[ワーカーモード](worker.md)と[ホットリロード](hot-reload.md)を完全にサポートしています。

インストールするには、PowerShellで以下を実行します：

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

または、[リリースページからWindows用アーカイブをダウンロード](https://github.com/php/frankenphp/releases)してください。
アーカイブには、FrankenPHPの実行ファイルとWindows用の公式PHPバイナリが含まれています。

FrankenPHPをバックグラウンドで実行し、起動時に自動的に開始するには、Windowsサービスとして登録します。
[Caddyのドキュメントで推奨されている](https://caddyserver.com/docs/running#windows-service)とおり、[WinSW](https://github.com/winsw/winsw)を使用します：

1. `frankenphp.exe`があるディレクトリに、[WinSWの最新バージョン](https://github.com/winsw/winsw/releases)を`frankenphp-service.exe`という名前でダウンロードします
2. 同じディレクトリに`frankenphp-service.xml`ファイルを作成します：

   ```xml
   <service>
     <id>frankenphp</id>
     <name>FrankenPHP</name>
     <description>The modern PHP app server (https://frankenphp.dev)</description>
     <executable>%BASE%\frankenphp.exe</executable>
     <arguments>run --config %BASE%\Caddyfile</arguments>
     <log mode="roll-by-time">
       <pattern>yyyy-MM-dd</pattern>
     </log>
   </service>
   ```

3. サービスをインストールして開始します：

   ```powershell
   .\frankenphp-service.exe install
   .\frankenphp-service.exe start
   ```

Windowsサービスはリロードできません。サービスを再起動せずに設定の変更をグレースフルに適用するには、以下を実行します：

```powershell
.\frankenphp.exe reload --config Caddyfile
```

## スタンドアロンバイナリの更新

FrankenPHPの新しいリリースを待たずにPHPとライブラリのセキュリティ修正を提供するため、最新リリースに添付されたバイナリは毎日再ビルドされ
（LinuxとmacOSはUTC午前0時、WindowsはUTC午前8時）、同じ名前で以前のバイナリを置き換えます。
そのため、チェックサムは日によって変わります。古いリリースに添付されたバイナリは再ビルドされません。

バイナリに含まれるPHPのバージョンを確認するには、以下を実行します：

```console
frankenphp version
```

すべてのバイナリは[GitHubのアーティファクト証明](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations)で署名されています。
ダウンロードした日にかかわらず、バイナリがFrankenPHPのCIでビルドされたことを確認するには、[GitHub CLI](https://cli.github.com)を使用します：

```console
gh attestation verify frankenphp-linux-x86_64 --repo php/frankenphp
```

デプロイにバイト単位で再現可能なバイナリが必要な場合（チェックサムを固定する場合など）は、デプロイ時にリリースページからダウンロードしないでください。
代わりに、検証済みのコピーを独自のアーティファクトリポジトリに保管するか、ダイジェストで固定した[Dockerイメージ](docker.md)（`dunglas/frankenphp@sha256:...`）を使用してください。
