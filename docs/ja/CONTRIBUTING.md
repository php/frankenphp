# コントリビューション

FrankenPHPのアーキテクチャの概要（スレッドの種類、ステートマシン、CGO境界、リクエストフロー）については、[内部構造のドキュメント](internals.md)を参照してください。

## PHPのコンパイル

### Dockerを使用する場合（Linux）

開発用Dockerイメージをビルドします：

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

このイメージには通常の開発ツール（Go、GDB、Valgrindなど）が含まれており、PHP設定ファイルは以下の場所に配置されます。

- php.ini: `/etc/frankenphp/php.ini` 開発用のプリセットが適用されたphp.iniファイルがデフォルトで提供されます。
- 追加の設定ファイル: `/etc/frankenphp/php.d/*.ini`
- PHP拡張モジュール: `/usr/lib/frankenphp/modules/`

お使いのDockerのバージョンが23.0未満の場合、dockerignore[パターンの問題](https://github.com/moby/moby/pull/42676)によりビルドに失敗します。以下のように`.dockerignore`にディレクトリを追加してください。

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### Dockerを使用しない場合（LinuxおよびmacOS）

[ソースからのコンパイル手順](https://frankenphp.dev/docs/compile/)に従い、`--debug`設定フラグを渡してください。

## テストスイートの実行

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Caddyモジュール

FrankenPHPのCaddyモジュール付きでCaddyをビルドします：

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

FrankenPHPのCaddyモジュール付きでCaddyを実行します：

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

サーバーは`127.0.0.1:80`で待ち受けています：

> [!NOTE]
> Dockerを使用している場合は、コンテナのポート80をバインドするか、コンテナ内で実行する必要があります。

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## 最小構成のテストサーバー

最小構成のテストサーバーをビルドします：

```console
cd internal/testserver/
go build
cd ../../
```

テストサーバーを実行します：

```console
cd testdata/
../internal/testserver/testserver
```

サーバーは`127.0.0.1:8080`で待ち受けています：

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Windowsでの開発

1. Gitが常に`lf`改行コードを使用するように設定します

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. Visual Studio、Git、Goをインストールします：

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. vcpkgをインストールします：

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [Windows用watcherライブラリの最新バージョンをダウンロード](https://github.com/e-dant/watcher/releases)し、`C:\watcher`という名前のディレクトリに展開します
5. [Windows用PHPおよびPHP SDKの最新の**スレッドセーフ**バージョンをダウンロード](https://windows.php.net/download/)し、`C:\php`と`C:\php-devel`という名前のディレクトリに展開します
6. FrankenPHPのGitリポジトリをクローンします：

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. 依存関係をインストールします：

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. 必要な環境変数を設定します（PowerShell）：

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. テストを実行します：

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. バイナリをビルドします：

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## Dockerイメージをローカルでビルドする

bakeプランを出力します：

```console
docker buildx bake -f docker-bake.hcl --print
```

amd64用のFrankenPHPイメージをローカルでビルドします：

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

arm64用のFrankenPHPイメージをローカルでビルドします：

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

arm64とamd64用のFrankenPHPイメージをスクラッチからビルドしてDocker Hubにプッシュします：

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## 静的ビルドでのセグメンテーション違反のデバッグ

1. GitHubからFrankenPHPバイナリのデバッグ版をダウンロードするか、デバッグシンボルを含む独自の静的ビルドを作成します：

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. 現在使用している`frankenphp`を、デバッグ版のFrankenPHP実行ファイルに置き換えます
3. 通常通りFrankenPHPを起動します（あるいは、GDBで直接FrankenPHPを開始することもできます：`gdb --args frankenphp run`）
4. GDBでプロセスにアタッチします：

   ```console
   gdb -p `pidof frankenphp`
   ```

5. 必要に応じて、GDBシェルで`continue`と入力します
6. FrankenPHPをクラッシュさせます
7. GDBシェルで`bt`と入力します
8. 出力結果をコピーします

## GitHub Actionsでのセグメンテーション違反のデバッグ

1. `.github/workflows/tests.yml`を開きます
2. PHPデバッグシンボルを有効にします

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. `tmate`を有効にしてコンテナに接続できるようにします

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. コンテナに接続します
5. `frankenphp.go`を開きます
6. `cgosymbolizer`を有効にします

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. モジュールを取得します：`go get`
8. コンテナ内で、GDBなどを使用できます：

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. バグが修正されたら、これらの変更をすべて元に戻します

## 開発環境のセットアップ（WSL/Unix）

### 初期セットアップ

[ソースからのコンパイル](https://frankenphp.dev/docs/compile/)の手順に従ってください。
以下の手順は、次の環境を前提としています：

- Goが`/usr/local/go`にインストールされている
- PHPのソースが`~/php-src`にクローンされている
- PHPが`/usr/local/bin/php`にビルドされている
- FrankenPHPのソースが`~/frankenphp`にクローンされている

### CGOグルーコード/PHPソース開発のためのCLionのセットアップ

1. CLionをインストールします（ホストOS上）

   - [JetBrains](https://www.jetbrains.com/clion/download/)からダウンロードします
   - 起動します（Windowsの場合はWSL内で）：

     ```bash
     clion &>/dev/null
     ```

2. CLionでプロジェクトを開きます

   - CLionを開く → Open → `~/frankenphp`ディレクトリを選択します
   - ビルドチェーンを追加します：Settings → Build, Execution, Deployment → Custom Build Targets
   - 任意のビルドターゲットを選択し、`Build`の下でExternal Toolを設定します（例えばgo buildという名前を付けます）
   - frankenphpをビルドするラッパースクリプトを`go_compile_frankenphp.sh`という名前で用意します

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - Programで`go_compile_frankenphp.sh`を選択します
   - Argumentsは空欄のままにします
   - Working Directory: `~/frankenphp/caddy/frankenphp`

3. 実行ターゲットを設定します

   - Run → Edit Configurationsに移動します
   - 以下を作成します：
     - frankenphp:
       - Type: Native Application
       - Target: 作成した`go build`ターゲットを選択します
       - Executable: `~/frankenphp/caddy/frankenphp/frankenphp`
       - Arguments: frankenphpの起動時に渡す引数（例：`php-cli test.php`）

4. CLionからGoファイルをデバッグします

   - 左側のProjectビューで\*.goファイルを右クリックします
   - Override file type → C/C++を選択します

   これで、C、C++、Goのファイルにブレークポイントを設定できます。
   php-srcからのインポートでシンタックスハイライトを有効にするには、CLionにインクルードパスを指定する必要がある場合があります。
   `~/frankenphp`に、以下の内容で`compile_flags.txt`ファイルを作成します：

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### FrankenPHP開発のためのGoLandのセットアップ

主なGo開発にはGoLandを使用しますが、そのデバッガーではCコードをデバッグできません。

1. GoLandをインストールします（ホストOS上）

   - [JetBrains](https://www.jetbrains.com/go/download/)からダウンロードします

     ```bash
     goland &>/dev/null
     ```

2. GoLandで開きます

   - GoLandを起動 → Open → `~/frankenphp`ディレクトリを選択します

---

### Goの設定

- Go Buildを選択します
  - Name `frankenphp`
  - Run kind: Directory
- Directory: `~/frankenphp/caddy/frankenphp`
- Output directory: `~/frankenphp/caddy/frankenphp`
- Working directory: `~/frankenphp/caddy/frankenphp`
- Environment（$(php-config ...)の出力に合わせて調整してください）：
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Program arguments: 例：`php-cli -i`

GoLandからCファイルをデバッグするには

- 左側のProjectビューで\*.cファイルを右クリックします
- Override file type → Goを選択します

これで、C、C++、Goのファイルにブレークポイントを設定できます。

---

### WindowsでのGoLandのセットアップ

1. [Windowsでの開発セクション](#windowsでの開発)の手順に従います

2. GoLandをインストールします

   - [JetBrains](https://www.jetbrains.com/go/download/)からダウンロードします
   - GoLandを起動します

3. GoLandで開きます

   - **Open**を選択 → `frankenphp`をクローンしたディレクトリを選択します

4. Go Buildを設定します

   - **Run** → **Edit Configurations**に移動します
   - **+**をクリックし、**Go Build**を選択します
   - Name: `frankenphp`
   - Run kind: **Directory**
   - Directory: `.\caddy\frankenphp`
   - Output directory: `.\caddy\frankenphp`
   - Working directory: `.\caddy\frankenphp`
   - Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Environment variables: [Windowsでの開発セクション](#windowsでの開発)を参照してください
   - Program arguments: 例：`php-server`

---

### デバッグと統合に関する注意事項

- PHP内部と`cgo`グルーコードのデバッグにはCLionを使用します
- 主なGo開発とデバッグにはGoLandを使用します
- 必要に応じて、C/Goの統合デバッグのためにFrankenPHPをCLionの実行構成として追加できますが、Goファイルではシンタックスハイライトが機能しません

## その他の開発リソース

- [uWSGIでのPHP埋め込み](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [NGINX UnitでのPHP埋め込み](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [Go言語でのPHP埋め込み (go-php)](https://github.com/deuill/go-php)
- [Go言語でのPHP埋め込み (GoEmPHP)](https://github.com/mikespook/goemphp)
- [C++でのPHP埋め込み](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [Sara Golemon 著『Extending and Embedding PHP』](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [TSRMLS_CCとは何か？](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [SDL バインディング](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Docker関連リソース

- [Bakeファイル定義](https://docs.docker.com/build/customize/bake/file-definition/)
- [`docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## 便利なコマンド

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## ドキュメントの翻訳

新しい言語でドキュメントとサイトを翻訳するには、
以下の手順で行ってください。

1. このリポジトリの`docs/`ディレクトリに、言語の2文字ISOコードを名前にした新しいディレクトリを作成します
2. `docs/`ディレクトリのルートにある全ての`.md`ファイルを新しいディレクトリにコピーします（翻訳のソースとして常に英語版を使用してください。英語版が最新版だからです）
3. ルートディレクトリから`README.md`と`CONTRIBUTING.md`ファイルを新しいディレクトリにコピーします
4. ファイルの内容を翻訳しますが、ファイル名は変更せず、`> [!`で始まる文字列も翻訳しないでください（これはGitHub用の特別なマークアップです）
5. 翻訳でプルリクエストを作成します
6. [サイトリポジトリ](https://github.com/dunglas/frankenphp-website/tree/main)で、`content/`、`data/`、`i18n/`ディレクトリの翻訳ファイルをコピーして翻訳します
7. 作成されたYAMLファイルの値を翻訳します
8. サイトリポジトリでプルリクエストを開きます
