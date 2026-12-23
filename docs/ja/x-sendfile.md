---
title: FrankenPHPでX-SendfileとX-Accel-Redirectを使用して大きなファイルを配信する
description: PHPコードの実行後に、X-SendfileまたはX-Accel-Redirectヘッダーを使用して大きな静的ファイルの配信をウェブサーバーに委譲するようFrankenPHPを設定します。
---

# 大きな静的ファイルを効率的に配信する （`X-Sendfile`/`X-Accel-Redirect`）

通常、静的ファイルはウェブサーバーによって直接配信されますが、
時にはファイルを送信する前にPHPコードを実行する必要があります。
例えば、アクセス制御、統計、カスタムHTTPヘッダーなど

残念ながら、PHPを使用して大きな静的ファイルを配信することは、
ウェブサーバーを直接使うより非効率的です（メモリ過負荷、パフォーマンス低下など）。

FrankenPHPでは、カスタマイズされたPHPコードを実行した**後**に、
静的ファイルの送信をウェブサーバーに委譲できます。

この機能を使うには、PHPアプリケーションは提供するファイルのパスを含む
カスタムHTTPヘッダーを定義するだけです。残りの処理はFrankenPHPが行います。

この機能は、Apacheでは **`X-Sendfile`** 、NGINXでは **`X-Accel-Redirect`** として知られています。

以下の例では、プロジェクトのドキュメントルートが`public/`ディレクトリであり、
`public/`ディレクトリの外部に保存されたファイルを
`private-files/`ディレクトリからPHPで提供したいと仮定します。

## FrankenPHPのCaddyfileでX-Accel-Redirectを設定する

まず、この機能を有効にするために以下の設定を`Caddyfile`に追加します：

```patch
	root public/
	# ...

+	# Symfony や Laravel など、Symfony HttpFoundation コンポーネントを使用するプロジェクトに必要
+	request_header X-Sendfile-Type x-accel-redirect
+	request_header X-Accel-Mapping ../private-files=/private-files
+
+	intercept {
+		@accel header X-Accel-Redirect *
+		handle_response @accel {
+			root private-files/
+			rewrite * {resp.header.X-Accel-Redirect}
+			method * GET
+
+			# セキュリティ強化のため、 PHP によって設定された X-Accel-Redirect ヘッダーを削除
+			header -X-Accel-Redirect
+
+			file_server
+		}
+	}

	php_server
```

## プレーンなPHPの場合

`private-files/`からの相対パスを`X-Accel-Redirect`ヘッダーの値として設定します：

```php
header('X-Accel-Redirect: file.txt');
```

## Symfony HttpFoundationコンポーネントを使用するプロジェクトの場合（Symfony、Laravel、Drupalなど）

この機能をSymfony HttpFoundationで使用する方法の詳細については、[Symfonyのドキュメント](symfony.md#大きな静的ファイルの配信x-sendfile)をご覧ください。
