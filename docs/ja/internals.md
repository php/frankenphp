---
title: "FrankenPHPの内部構造: スレッド、ステートマシン、CGO"
description: "FrankenPHPの内部の仕組み: PHP ZTSスレッドプール、Goのステートマシン、PHP SAPIとのCGO境界、自動スケーリング、スレッドごとの環境サンドボックス。"
---

# 内部構造

このドキュメントでは、スレッド管理、ステートマシン、GoとC/PHP間のCGO境界を中心に、FrankenPHPの内部アーキテクチャについて説明します。

## FrankenPHPのアーキテクチャの概要

FrankenPHPは、CGOを介してPHPインタープリターをGoに直接埋め込みます。PHPのZTS（Zend Thread Safety）モデルの要件により、PHPの各実行は（goroutineではなく）実際のPOSIXスレッド上で行われます。Goはステートマシンを通じてこれらのスレッドを統括し、CはPHP SAPIのライフサイクルを処理します。

主なレイヤーは以下のとおりです：

1. **Goレイヤー**（`frankenphp.go`、`phpthread.go`、`thread*.go`、`scaling.go`などのトップレベルの`*.go`ファイル）: スレッドプールの管理、リクエストのルーティング、自動スケーリング
2. **Cレイヤー**（`frankenphp.c`、`frankenphp.h`）: PHP SAPIの実装、スクリプト実行ループ、スーパーグローバルの管理
3. **ステートマシン**（`internal/state/`）: GoのgoroutineとCスレッド間の同期

## FrankenPHPのスレッドの種類

### メインスレッド（`phpmainthread.go`）

メインPHPスレッド（`phpMainThread`）は、PHPランタイムを初期化します：

1. `php.ini`の上書き設定を適用します
2. サンドボックス化のために環境のスナップショット（`main_thread_env`）を取得します
3. PHP SAPIモジュールを起動します
4. Go側に準備完了を通知します

メインスレッドは、サーバーの存続期間中ずっと動作し続けます。他のすべてのスレッドは、メインスレッドが`Ready`を通知した後に起動されます。

### 通常スレッド（`threadregular.go`）

1回の呼び出しで1つのリクエストを処理する、従来型のPHPスクリプトを処理します。各リクエストの流れは以下のとおりです：

1. `requestChan`または共有の`regularRequestChan`を介してリクエストを受信します
2. `beforeScriptExecution()`からスクリプトのファイル名を返します
3. CレイヤーがPHPスクリプトを実行します
4. `afterScriptExecution()`がリクエストコンテキストを閉じます

### ワーカースレッド（`threadworker.go`）

複数のリクエストにわたってPHPスクリプトを存続させます。PHPスクリプトは、ループ内で`frankenphp_handle_request()`を呼び出します：

1. `beforeScriptExecution()`がワーカースクリプトのファイル名を返します
2. CレイヤーがPHPスクリプトの実行を開始します
3. PHPスクリプトが`frankenphp_handle_request()`を呼び出し、これがGoの`waitForWorkerRequest()`を呼び出します
4. Goはリクエストが到着するまでブロックし、その後リクエストコンテキストをセットアップします
5. PHPのコールバックがリクエストを処理します
6. `go_frankenphp_finish_worker_request()`がリクエストコンテキストをクリーンアップします
7. PHPスクリプトがステップ3に戻ります

スクリプトの終了後、ワーカーが少なくとも一度`frankenphp_handle_request()`に到達していれば、（正常終了か致命的なエラーによる終了かにかかわらず）直ちに再起動されます。指数的バックオフは、スクリプトが一度も`frankenphp_handle_request()`に到達せずに終了する、連続した起動失敗にのみ適用されます。

## FrankenPHPのスレッドステートマシン

各スレッドは、そのライフサイクルを管理する`ThreadState`（`internal/state/state.go`で定義）を持ちます。ステートマシンは、すべての状態遷移に`sync.RWMutex`を使用し、ブロッキング待機にはチャネルベースのサブスクライバーパターンを使用します。

### FrankenPHPのスレッドの状態

```text
Lifecycle:        Reserved → BootRequested → Booting → Inactive → Ready ⇄ (processing)
                                                                    ↓
Shutdown:                                                     ShuttingDown → Done → Reserved
                                                                    ↑
Restart (admin/watcher):                                      Restarting → Yielding → Ready
                                                                    ↑
ZTS reboot (max_requests):                                    Rebooting → RebootReady → Ready
                                                                    ↑
Handler transition:                                       TransitionRequested → TransitionInProgress → TransitionComplete
```

すべての状態は`internal/state/state.go`で定義されています：

| 状態 | 説明 |
| --- | --- |
| `Reserved` | スレッドスロットは割り当て済みですが、起動していません。オンデマンドで起動できます。 |
| `BootRequested` | 起動が（メインスレッドなどによって）キューに入れられましたが、POSIXスレッドはまだ開始していません。 |
| `Booting` | 基盤となるPOSIXスレッドが起動中です。 |
| `Inactive` | スレッドは動作していますが、ハンドラーが割り当てられていません。メモリ使用量は最小限です。 |
| `Ready` | スレッドにハンドラーがあり、処理を受け付ける準備ができています。 |
| `ShuttingDown` | スレッドがシャットダウン中です。 |
| `Done` | スレッドが完全にシャットダウンしました。再利用できるように`Reserved`に戻ります。 |
| `Restarting` | ワーカースレッドが（admin APIやファイルウォッチャーなどによって）再起動中です。 |
| `Yielding` | ワーカースレッドが制御を譲り、再アクティブ化を待っています。 |
| `Rebooting` | ワーカースレッドが、（`max_requests`などによる）ZTSの完全な再起動のためにCループを終了しています。 |
| `RebootReady` | Cスレッドが終了してZTSの状態がクリーンアップされ、新しいCスレッドを生成する準備ができています。 |
| `TransitionRequested` | Go側からハンドラーの変更が要求されました。 |
| `TransitionInProgress` | Cスレッドが遷移要求を確認しました。 |
| `TransitionComplete` | Go側が新しいハンドラーを設定しました。 |

### ステートマシンの主な操作

**`RequestSafeStateChange(nextState)`**: 外部のgoroutineが状態の変更を要求する主な方法です。この操作は以下のように動作します：

- `Ready`または`Inactive`からは（ミューテックスの下で）アトミックに成功します
- `ShuttingDown`、`Done`、`Reserved`からは直ちに`false`を返します
- その他の状態からはブロックして再試行し、`Ready`、`Inactive`、または`ShuttingDown`になるのを待ちます

これにより相互排他が保証されます。特定のスレッドに対して同時に成功できるのは、`shutdown()`、`setHandler()`、`drainWorkerThreads()`のうち1つだけです。

**`WaitFor(states...)`**: スレッドが指定された状態のいずれかに達するまでブロックします。チャネルベースのサブスクライバーパターンを使用するため、待機側は効率的に通知を受け取ります。

**`Set(nextState)`**: 無条件の状態変更です。スレッド自身が（Cコールバックから）状態遷移を通知するために使用します。

**`CompareAndSwap(compareTo, swapTo)`**: アトミックなcompare-and-swapです。起動時の初期化に使用されます。

### ハンドラー遷移プロトコル

スレッドがハンドラーを変更する必要がある場合（例：非アクティブからワーカーへ）：

```text
Go side (setHandler)           C side (PHP thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  TransitionRequested)
close(drainChan)
                               detects drain
                               Set(TransitionInProgress)
WaitFor(TransitionInProgress)
  → unblocked                  WaitFor(TransitionComplete)
handler = newHandler
drainChan = make(chan struct{})
Set(TransitionComplete)
                                 → unblocked
                               newHandler.beforeScriptExecution()
```

このプロトコルにより、ハンドラーポインターの読み取りと書き込みが同時に行われないことが保証されます。

### ワーカー再起動プロトコル

ワーカーが再起動される場合（例：admin API経由）：

```text
Go side (RestartWorkers)       C side (worker thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  Restarting)
close(drainChan)
                               detects drain in waitForWorkerRequest()
                               returns false → PHP script exits
                               beforeScriptExecution():
                                 state is Restarting →
                                 Set(Yielding)
WaitFor(Yielding)
  → unblocked                    WaitFor(Ready, ShuttingDown)
drainChan = make(chan struct{})
Set(Ready)
                                 → unblocked
                               beforeScriptExecution() recurse:
                                 state is Ready → normal execution
```

## GoとPHP間のCGO境界

### エクスポートされたGo関数

CコードはCGOエクスポートを介してGo関数を呼び出します。主なコールバックは以下のとおりです：

| 関数 | 呼び出されるタイミング |
| --- | --- |
| `go_frankenphp_before_script_execution` | Cループが次に実行するスクリプトを必要とするとき |
| `go_frankenphp_after_script_execution` | PHPスクリプトの実行が完了したとき |
| `go_frankenphp_worker_handle_request_start` | ワーカーの`frankenphp_handle_request()`が呼び出されたとき |
| `go_frankenphp_finish_worker_request` | ワーカーのリクエストハンドラーが戻ったとき |
| `go_ub_write` | PHPが出力を生成したとき（`echo`など） |
| `go_read_post` | PHPがPOSTボディを読み取るとき（`php://input`） |
| `go_read_cookies` | PHPがCookieを読み取るとき |
| `go_write_headers` | PHPがレスポンスヘッダーを送信するとき |
| `go_sapi_flush` | PHPが出力をフラッシュするとき |
| `go_log_attrs` | PHPが構造化メッセージをログに記録するとき |

これらの関数はすべて、呼び出し元のスレッドを識別する`threadIndex`パラメータを受け取ります。これは、スレッドの初期化時に設定されるCのスレッドローカル変数（`__thread uintptr_t thread_index`）です。

### Cスレッドのメインループ

各PHPスレッドは、`frankenphp.c`の`php_thread()`を実行します：

```c
// frankenphp.c: php_thread() のメインスクリプト実行ループ
while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
    php_request_startup();
    php_execute_script(&file_handle);
    php_request_shutdown();
    go_frankenphp_after_script_execution(thread_index, exit_status);
}
```

ベイルアウト（PHPの致命的なエラー）は`zend_catch`によって捕捉され、スレッドが異常としてマークされて、クリーンアップが強制されます。

### CGO境界をまたぐメモリ管理

- **Go → C文字列**: `C.CString()`は`malloc()`でメモリを割り当てます。解放はC側の責任です（例：`frankenphp_free_request_context()`はCookieデータを解放します）。
- **Go文字列のピン留め**: `phpThread`（`phpthread.go`内）には、Goの[`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner)が埋め込まれています。`thread.Pin()` / `thread.Unpin()`は、Cから参照されるGoのメモリをコピーせずに存続させます。スレッドのピン留めは、スクリプトの実行が終わるたびに解除されます。
- **PHPのメモリ**: Zendのメモリマネージャー（`emalloc`/`efree`）によって管理されます。リクエストのシャットダウン時に自動的に解放されます。

## FrankenPHPのスレッドの自動スケーリング

FrankenPHPは、需要に応じてPHPスレッドの数を自動的にスケールできます（`scaling.go`）。

### 自動スケーリングの設定

- `num_threads`: ワーカーが処理しないリクエスト用に起動時に開始されるスレッド数。ワーカーのスレッドはこれに追加されます
- `max_threads`: 許可されるスレッドの最大数。ワーカーと自動スケーリングされたスレッドを含みます

### スケールアップ

専用のgoroutineが、バッファなしの`scaleChan`から読み取ります：

1. リクエストハンドラーが利用可能なスレッドを見つけられません
2. リクエストコンテキストを`scaleChan`に送信します
3. スケーリング用goroutineが以下を確認します：
   - リクエストが十分長く停滞しているか？（最低5ミリ秒）
   - CPU使用率がしきい値（80%）を下回っているか？
   - スレッド数の上限に達しているか？
4. すべてのチェックに合格すると、新しいスレッドが起動されて割り当てられます

### スケールダウン

別のgoroutineが、アイドル状態の自動スケーリングされたスレッドを定期的に（5秒ごとに）確認します。`maxIdleTime`（デフォルト5秒）より長くアイドル状態にある`Ready`状態のスレッドは、`Inactive`に変換されます（1サイクルあたり最大10個）。スレッドが完全に停止されることはありません。そのためのコードパスは存在しますが、一部のPECL拡張モジュールがメモリをリークし、スレッドの正常なシャットダウンを妨げるため、現在は無効になっています。

## スレッドごとの環境サンドボックス

FrankenPHPは、環境変数をスレッドごとにサンドボックス化します：

1. 起動時に、メインスレッドが`os.Environ()`のスナップショットを`main_thread_env`（PHPの`HashTable`）に取得します。
2. `$_SERVER`は、`main_thread_env`のコピーにリクエスト固有の変数を加えて構築されます（`frankenphp_register_server_vars`内）。ワーカースクリプトの各イテレーションを含め、リクエストごとに再構築されます。
3. `$_ENV`には、同じスナップショットからPHPの`php_import_environment_variables`フックを通じて値が設定されます。通常モードでは、これはスクリプトの実行ごとに1回行われます。ワーカーモードでは、ワーカースクリプトの開始時に1回だけ行われ、ワーカーのリクエスト間で再構築**されません**。そのため、`$_ENV`への書き込みはリクエスト間で漏洩します（[ワーカーモード](worker.md)を参照）。
4. `frankenphp_getenv()`は、スレッドローカルなレイヤーから順に変数を検索し、最初に一致したものを使用します。順序は、`sandboxed_env`（`putenv()`による書き込みと削除）、`prepared_env`（現在のリクエストの`env`。ワーカーの各リクエスト後に解放されます）、`worker_env`（ワーカースクリプトの`env`。すべてのリクエストで保持されます）、`main_thread_env`です。`putenv()`による書き込みは`sandboxed_env`にのみ反映され、プロセスグローバルなOS環境を**決して**変更しません。そのため、あるリクエストが設定した値は、Go/Caddy側、子プロセス（`proc_open`、`exec`など）、他のスレッドからは見えません。これにより、グローバルなC環境での競合も回避されます。
5. `reset_sandboxed_environment()`は、PHPスクリプトの実行が終わるたびに`sandboxed_env`を解放します。通常モードではリクエストごとに行われます。ワーカーモードではワーカースクリプト自体が終了したときにのみ実行されるため、`putenv()`による書き込みは、スクリプトが再起動するまで、同じスレッド上の後続のワーカーリクエストから見えます。

## リクエストフロー（通常モード）

1. HTTPリクエストがCaddyに到着します
2. FrankenPHPのCaddyモジュールがPHPスクリプトのパスを解決します
3. リクエストとスクリプトの情報を含む`frankenPHPContext`が作成されます
4. コンテキストが`requestChan`を介して利用可能な通常スレッドに送信されます
5. スレッドの`beforeScriptExecution()`がスクリプトのファイル名を返します
6. CレイヤーがPHPスクリプトを実行します
7. 実行中、GoのコールバックがI/Oを処理します（`go_ub_write`、`go_read_post`など）
8. 実行後、`afterScriptExecution()`が完了を通知します
9. レスポンスがクライアントに送信されます

## リクエストフロー（ワーカーモード）

1. HTTPリクエストがCaddyに到着します
2. FrankenPHPのCaddyモジュールが、このリクエストのワーカーを解決します
3. `frankenPHPContext`が作成されます
4. コンテキストが、ワーカーの`requestChan`または特定のスレッドの`requestChan`に送信されます
5. ワーカースレッドの`waitForWorkerRequest()`がコンテキストを受信します
6. PHPの`frankenphp_handle_request()`のコールバックが呼び出されます
7. コールバックが戻った後、`go_frankenphp_finish_worker_request()`がクリーンアップします
8. ワーカーが`waitForWorkerRequest()`に戻ります
