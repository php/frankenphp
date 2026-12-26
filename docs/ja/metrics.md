---
title: FrankenPHPのスレッドとワーカーのPrometheusメトリクス
description: FrankenPHPがCaddyを通じて公開するPrometheus互換メトリクスの一覧。PHPスレッド、ワーカー、リクエスト時間、キューの深さ、クラッシュ、再起動を扱います。
---

# メトリクス

> [!TIP]
> リアルタイムダッシュボードや本番環境の監視を含む完全なオブザーバビリティ構成については、[オブザーバビリティ](observability.md)ページを参照してください。

## Prometheusエクスポート

[Caddyのメトリクス](https://caddyserver.com/docs/metrics)が有効になっていると、FrankenPHPは以下のメトリクスを公開します：

- `frankenphp_total_threads`: 自動スケーリングによって追加されたものを含む、開始されたPHPスレッドの数。
- `frankenphp_busy_threads`: 現在リクエストを処理中のPHPスレッドの数（実行中のワーカーは常にスレッドを消費します）。
- `frankenphp_queue_depth`: 通常のキューに入っているリクエストの数。
- `frankenphp_total_workers{worker="[worker_name]"}`: ワーカーの総数。
- `frankenphp_busy_workers{worker="[worker_name]"}`: 現在リクエストを処理中のワーカーの数。
- `frankenphp_worker_request_time{worker="[worker_name]"}`: すべてのワーカーがリクエストの処理に費やした時間。
- `frankenphp_worker_request_count{worker="[worker_name]"}`: すべてのワーカーが処理したリクエストの数。
- `frankenphp_ready_workers{worker="[worker_name]"}`: 少なくとも一度は `frankenphp_handle_request` を呼び出したワーカーの数。
- `frankenphp_worker_crashes{worker="[worker_name]"}`: ワーカーが予期せず終了した回数。
- `frankenphp_worker_restarts{worker="[worker_name]"}`: ワーカーが意図的に再起動された回数。
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: キューに入っているリクエストの数。
- `frankenphp_opcache_restarts{reason="[reason]"}`: （実験的）理由（`oom`、`hash`、`manual`）別にスケジュールされた、OPcacheの共有メモリの再起動回数。PHP 8.4以降。

ワーカーメトリクスの`[worker_name]`プレースホルダーは、Caddyfileに指定されたワーカー名に置き換えられます。ワーカー名が指定されていない場合は、ワーカーファイルの絶対パスが使用されます。

OPcacheは、キャッシュが満杯になり、かつ無効化によってその `opcache.max_wasted_percentage` を超える割合が無駄になっている場合に再起動をスケジュールします。再起動は次のリクエストの開始時に実行されます。それまでキャッシュは無効になり、実行中のPHPスレッドが古いメモリを参照し続けている場合があるため、プロセスがクラッシュする可能性があります。このカウンターはゼロのままであるべきです。`opcache.memory_consumption`、`opcache.max_accelerated_files`、または `opcache.max_wasted_percentage` を引き上げてください。FrankenPHPは `opcache_reset()` を上書きするため、`manual` が現れることはありません。再起動はそのたびにログにも記録されます。このメトリクスは、OPcacheがZTS環境で再起動を安全に処理できるようになった時点で削除されます。

## スレッド状態エンドポイント

FrankenPHPは、[Caddy admin API](https://caddyserver.com/docs/api)を通じて `/frankenphp/threads` エンドポイントを公開します。
アクティブなすべてのPHPスレッドのスナップショットをJSONで返すため、デバッグやオブザーバビリティツールの構築に役立ちます。

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### レスポンス形式

エンドポイントは、以下の構造のJSONオブジェクトを返します：

```json
{
    "ThreadDebugStates": [
        {
            "Index": 0,
            "Name": "worker-/path/to/worker.php",
            "State": "ready",
            "IsWaiting": true,
            "IsBusy": false,
            "WaitingSinceMilliseconds": 1234,
            "CurrentURI": "",
            "CurrentMethod": "",
            "RequestStartedAt": 0,
            "RequestCount": 42,
            "MemoryUsage": 2097152
        }
    ],
    "ReservedThreadCount": 3
}
```

### フィールド

| フィールド | 型 | 説明 |
|---|---|---|
| `ReservedThreadCount` | integer | 自動スケーリング用に予約され、まだアクティブになっていないスレッドの数。 |

`ThreadDebugStates` の各エントリには以下が含まれます：

| フィールド | 型 | 説明 |
|---|---|---|
| `Index` | integer | スレッドのインデックス。 |
| `Name` | string | スレッドの名前（例：ワーカーファイルのパス）。 |
| `State` | string | スレッドの内部状態（例：`ready`、`shutting down`）。 |
| `IsWaiting` | boolean | スレッドがリクエストを待機しているかどうか。 |
| `IsBusy` | boolean | スレッドが現在リクエストを処理しているかどうか。 |
| `WaitingSinceMilliseconds` | integer | スレッドがアイドル状態になってからの時間（ミリ秒）。スレッドがビジー状態の場合は `0`。 |
| `CurrentURI` | string | 現在処理中のURI。スレッドがアイドル状態の場合は空。 |
| `CurrentMethod` | string | 現在のリクエストのHTTPメソッド（例：`GET`、`POST`）。スレッドがアイドル状態の場合は空。 |
| `RequestStartedAt` | integer | 現在のリクエストが開始された時刻のUnixタイムスタンプ（ミリ秒）。スレッドがアイドル状態の場合は `0`。 |
| `RequestCount` | integer | このスレッドが開始してから処理したリクエストの総数。 |
| `MemoryUsage` | integer | スレッドの現在のPHPメモリ使用量（バイト）。 |
