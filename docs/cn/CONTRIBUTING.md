# 贡献

有关 FrankenPHP 架构的概述（线程类型、状态机、CGO 边界、请求流程），请参阅[内部机制文档](internals.md)。

## 编译 PHP

### 使用 Docker (Linux)

构建开发环境 Docker 镜像：

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

该镜像包含常用的开发工具（Go、GDB、Valgrind 等）并使用以下 php 设置位置

- php.ini: `/etc/frankenphp/php.ini` 默认提供了一个带有开发预设的 php.ini 文件。
- 附加配置文件: `/etc/frankenphp/php.d/*.ini`
- php 扩展: `/usr/lib/frankenphp/modules/`

如果你的 Docker 版本低于 23.0，则会因为 dockerignore [pattern issue](https://github.com/moby/moby/pull/42676) 而导致构建失败。将目录添加到 `.dockerignore`。

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### 不使用 Docker (Linux 和 macOS)

[按照说明从源代码编译](https://frankenphp.dev/docs/compile/) 并传递 `--debug` 配置标志。

## 运行测试套件

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Caddy 模块

使用 FrankenPHP Caddy 模块构建 Caddy：

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

使用 FrankenPHP Caddy 模块运行 Caddy：

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

服务器正在监听 `127.0.0.1:80`：

> [!NOTE]
> 如果你正在使用 Docker，你必须绑定容器的 80 端口或者在容器内部执行命令。

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## 最小测试服务器

构建最小测试服务器：

```console
cd internal/testserver/
go build
cd ../../
```

运行测试服务器：

```console
cd testdata/
../internal/testserver/testserver
```

服务器正在监听 `127.0.0.1:8080`：

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Windows 开发

1. 配置 Git 始终使用 `lf` 行尾

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. 安装 Visual Studio、Git 和 Go：

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. 安装 vcpkg：

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [下载适用于 Windows 的最新版 watcher 库](https://github.com/e-dant/watcher/releases)，并将其解压到名为 `C:\watcher` 的目录中
5. [下载适用于 Windows 的最新 **Thread Safe** 版 PHP 和 PHP SDK](https://windows.php.net/download/)，将它们分别解压到名为 `C:\php` 和 `C:\php-devel` 的目录中
6. 克隆 FrankenPHP Git 仓库：

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. 安装依赖项：

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. 配置所需的环境变量（PowerShell）：

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. 运行测试：

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. 构建二进制文件：

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## 本地构建 Docker 镜像

打印 bake 计划:

```console
docker buildx bake -f docker-bake.hcl --print
```

本地构建 amd64 的 FrankenPHP 镜像：

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

本地构建 arm64 的 FrankenPHP 镜像：

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

从头开始为 arm64 和 amd64 构建 FrankenPHP 镜像并推送到 Docker Hub：

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## 使用静态构建调试分段错误

1. 从 GitHub 下载 FrankenPHP 二进制文件的调试版本或创建包含调试符号的自定义静态构建：

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. 将当前版本的 `frankenphp` 替换为 debug FrankenPHP 可执行文件
3. 照常启动 FrankenPHP（或者，你可以直接使用 GDB 启动 FrankenPHP： `gdb --args frankenphp run`）
4. 使用 GDB 附加到进程：

   ```console
   gdb -p `pidof frankenphp`
   ```

5. 如有必要，请在 GDB shell 中输入 `continue`
6. 使 FrankenPHP 崩溃
7. 在 GDB shell 中输入 `bt`
8. 复制输出

## 在 GitHub Actions 中调试分段错误

1. 打开 `.github/workflows/tests.yml`
2. 启用 PHP 调试符号

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. 启用 `tmate` 以连接到容器

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. 连接到容器
5. 打开 `frankenphp.go`
6. 启用 `cgosymbolizer`

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. 下载模块： `go get`
8. 在容器中，可以使用 GDB 等工具：

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. 当错误修复后，恢复所有这些更改

## 开发环境设置（WSL/Unix）

### 初始设置

按照[从源代码编译](https://frankenphp.dev/docs/compile/)中的说明进行操作。
以下步骤假定环境如下：

- Go 安装在 `/usr/local/go`
- PHP 源代码克隆到 `~/php-src`
- PHP 构建在：`/usr/local/bin/php`
- FrankenPHP 源代码克隆到 `~/frankenphp`

### 用于 CGO 胶水代码/PHP 源代码开发的 CLion 设置

1. 安装 CLion（在你的宿主操作系统上）

   - 从 [JetBrains](https://www.jetbrains.com/clion/download/) 下载
   - 启动（如果使用 Windows，则在 WSL 中）：

     ```bash
     clion &>/dev/null
     ```

2. 在 CLion 中打开项目

   - 打开 CLion → Open → 选择 `~/frankenphp` 目录
   - 添加构建链：Settings → Build, Execution, Deployment → Custom Build Targets
   - 选择任意 Build Target，在 `Build` 下设置一个 External Tool（例如命名为 go build）
   - 设置一个为你构建 frankenphp 的包装脚本，命名为 `go_compile_frankenphp.sh`

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - 在 Program 下，选择 `go_compile_frankenphp.sh`
   - Arguments 留空
   - Working Directory：`~/frankenphp/caddy/frankenphp`

3. 配置运行目标

   - 转到 Run → Edit Configurations
   - 创建：
     - frankenphp：
       - Type：Native Application
       - Target：选择你创建的 `go build` 目标
       - Executable：`~/frankenphp/caddy/frankenphp/frankenphp`
       - Arguments：你想用来启动 frankenphp 的参数，例如 `php-cli test.php`

4. 从 CLion 调试 Go 文件

   - 在左侧的 Project 视图中右键单击一个 \*.go 文件
   - Override file type → C/C++

   现在你可以在 C、C++ 和 Go 文件中设置断点。
   要为来自 php-src 的导入启用语法高亮，你可能需要告诉 CLion 包含路径。
   在 `~/frankenphp` 中创建一个 `compile_flags.txt` 文件，内容如下：

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### 用于 FrankenPHP 开发的 GoLand 设置

使用 GoLand 进行主要的 Go 开发，但其调试器无法调试 C 代码。

1. 安装 GoLand（在你的宿主操作系统上）

   - 从 [JetBrains](https://www.jetbrains.com/go/download/) 下载

     ```bash
     goland &>/dev/null
     ```

2. 在 GoLand 中打开

   - 启动 GoLand → Open → 选择 `~/frankenphp` 目录

---

### Go 配置

- 选择 Go Build
  - Name `frankenphp`
  - Run kind：Directory
- Directory：`~/frankenphp/caddy/frankenphp`
- Output directory：`~/frankenphp/caddy/frankenphp`
- Working directory：`~/frankenphp/caddy/frankenphp`
- Environment（请根据你的 $(php-config ...) 输出进行调整）：
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Go tool arguments：`-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Program arguments：例如 `php-cli -i`

从 GoLand 调试 C 文件

- 在左侧的 Project 视图中右键单击一个 \*.c 文件
- Override file type → Go

现在你可以在 C、C++ 和 Go 文件中设置断点。

---

### Windows 上的 GoLand 设置

1. 按照 [Windows 开发部分](#windows-开发)进行操作

2. 安装 GoLand

   - 从 [JetBrains](https://www.jetbrains.com/go/download/) 下载
   - 启动 GoLand

3. 在 GoLand 中打开

   - 选择 **Open** → 选择你克隆 `frankenphp` 的目录

4. 配置 Go Build

   - 转到 **Run** → **Edit Configurations**
   - 单击 **+** 并选择 **Go Build**
   - Name：`frankenphp`
   - Run kind：**Directory**
   - Directory：`.\caddy\frankenphp`
   - Output directory：`.\caddy\frankenphp`
   - Working directory：`.\caddy\frankenphp`
   - Go tool arguments：`-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Environment variables：请参阅 [Windows 开发部分](#windows-开发)
   - Program arguments：例如 `php-server`

---

### 调试和集成说明

- 使用 CLion 调试 PHP 内部机制和 `cgo` 胶水代码
- 使用 GoLand 进行主要的 Go 开发和调试
- 如有需要，可以在 CLion 中将 FrankenPHP 添加为运行配置，以进行统一的 C/Go 调试，但 Go 文件中的语法高亮将不起作用

## 其他开发资源

- [PHP 嵌入 uWSGI](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [PHP 嵌入 NGINX Unit](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [PHP 嵌入 Go (go-php)](https://github.com/deuill/go-php)
- [PHP 嵌入 Go (GoEmPHP)](https://github.com/mikespook/goemphp)
- [PHP 嵌入 C++](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [扩展和嵌入 PHP 作者：Sara Golemon](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [TSRMLS_CC 到底是什么？](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [SDL 绑定](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Docker 相关资源

- [Bake 文件定义](https://docs.docker.com/build/customize/bake/file-definition/)
- [`docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## 有用的命令

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## 翻译文档

要将文档和网站翻译成新语言，请按照下列步骤操作：

1. 在此存储库的 `docs/` 目录中创建一个以语言的 2 个字符的 ISO 代码命名的新目录
2. 将 `docs/` 目录根目录中的所有 `.md` 文件复制到新目录中（始终使用英文版本作为翻译源，因为它始终是最新的）
3. 将 `README.md` 和 `CONTRIBUTING.md` 文件从根目录复制到新目录
4. 翻译文件的内容，但不要更改文件名，也不要翻译以 `> [!` 开头的字符串（这是 GitHub 的特殊标记）
5. 创建翻译的拉取请求
6. 在 [站点存储库](https://github.com/dunglas/frankenphp-website/tree/main) 中，复制并翻译 `content/`、`data/` 和 `i18n/` 目录中的翻译文件
7. 翻译创建的 YAML 文件中的值
8. 在站点存储库上打开拉取请求
