---
title: メトリクス、ログ、Ember TUIによるFrankenPHPのオブザーバビリティ
description: Prometheusメトリクス、構造化ログ、Ember TUIダッシュボード、カスタムGrafanaスクレイピング構成を使用して、開発環境と本番環境でFrankenPHPを監視します。
---

# オブザーバビリティ

FrankenPHPには、[Prometheus互換のメトリクス](metrics.md)と[構造化ロギング](logging.md)というオブザーバビリティ機能が組み込まれています。
これらの機能を以下の推奨ツールと組み合わせることで、開発環境と本番環境におけるPHPアプリケーションの挙動を完全に把握できます。

## Ember TUIとPrometheusエクスポーター

[Ember](https://github.com/alexandre-daubois/ember)は、FrankenPHPを監視する最も使いやすい方法です。

Caddyのadmin APIに接続してFrankenPHPと深く統合し、設定も外部インフラも不要で、リアルタイムに状態を可視化します。

開発環境と本番環境の両方での使用を想定して設計されており、ローカルで使用するTUIダッシュボードと、本番環境の監視用のPrometheusエクスポートデーモンモードを備えています。

> [!TIP]
> 機能の全一覧とセットアップの詳細については、[Emberのドキュメント](https://github.com/alexandre-daubois/ember)を参照してください。

## メトリクス

[Caddyのメトリクス](https://caddyserver.com/docs/metrics)が有効な場合、FrankenPHPはスレッド、ワーカー、リクエスト処理、キューの深さに関するPrometheus互換のメトリクスを公開します。

利用可能なメトリクスの全一覧については、[メトリクス](metrics.md)ページを参照してください。

## ロギング

FrankenPHPはCaddyのロギングシステムと統合されており、重大度レベルとコンテキストデータを伴う構造化ロギング用の`frankenphp_log()`を提供します。これにより、Datadog、Grafana Loki、Elasticなどのプラットフォームに簡単に取り込めます。

使用方法の詳細については、[ロギング](logging.md)ページを参照してください。

## カスタムPrometheus/Grafana構成

独自の監視スタックを使用したい場合は、FrankenPHPのメトリクスを直接スクレイピングできます。
2つの方法があります：

1. **Caddyを直接スクレイピングする**: Caddyはadminエンドポイント（デフォルト: `localhost:2019/metrics`）でメトリクスを公開します
2. **Ember経由でスクレイピングする**: Emberを`--expose`付きで実行すると、FrankenPHPのメトリクスに加えて、Caddyのデータから算出したメトリクス（RPS、レイテンシのパーセンタイル、エラー率）を専用のエンドポイントで公開します
