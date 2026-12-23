# Участие в проекте

Обзор архитектуры FrankenPHP (типы потоков, конечный автомат, граница CGO, путь запроса) см. в [документации по внутреннему устройству](internals.md).

## Компиляция PHP

### С помощью Docker (Linux)

Создайте образ Docker для разработки:

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

Образ содержит стандартные инструменты для разработки (Go, GDB, Valgrind и др.) и использует следующие пути для настроек PHP

- php.ini: `/etc/frankenphp/php.ini` По умолчанию предоставляется файл php.ini с настройками для разработки.
- дополнительные файлы конфигурации: `/etc/frankenphp/php.d/*.ini`
- расширения php: `/usr/lib/frankenphp/modules/`

Если ваша версия Docker ниже 23.0, сборка может завершиться ошибкой из-за [проблемы с шаблонами dockerignore](https://github.com/moby/moby/pull/42676). Добавьте в `.dockerignore` следующие директории:

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### Без Docker (Linux и macOS)

[Следуйте инструкциям по компиляции из исходников](https://frankenphp.dev/docs/compile/) и укажите флаг конфигурации `--debug`.

## Запуск тестов

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Модуль Caddy

Соберите Caddy с модулем FrankenPHP:

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

Запустите Caddy с модулем FrankenPHP:

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

Сервер будет доступен по адресу `127.0.0.1:80`:

> [!NOTE]
> Если вы используете Docker, вам нужно либо пробросить порт 80 контейнера, либо выполнять команды внутри контейнера

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## Минимальный тестовый сервер

Соберите минимальный тестовый сервер:

```console
cd internal/testserver/
go build
cd ../../
```

Запустите тестовый сервер:

```console
cd testdata/
../internal/testserver/testserver
```

Сервер будет доступен по адресу `127.0.0.1:8080`:

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Разработка в Windows

1. Настройте Git так, чтобы всегда использовались окончания строк `lf`

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. Установите Visual Studio, Git и Go:

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. Установите vcpkg:

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [Скачайте последнюю версию библиотеки watcher для Windows](https://github.com/e-dant/watcher/releases) и распакуйте ее в директорию с именем `C:\watcher`
5. [Скачайте последнюю **потокобезопасную (Thread Safe)** версию PHP и PHP SDK для Windows](https://windows.php.net/download/), распакуйте их в директории с именами `C:\php` и `C:\php-devel`
6. Клонируйте Git-репозиторий FrankenPHP:

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. Установите зависимости:

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. Настройте необходимые переменные окружения (PowerShell):

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. Запустите тесты:

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. Соберите бинарный файл:

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## Локальная сборка Docker-образов

Выведите план bake:

```console
docker buildx bake -f docker-bake.hcl --print
```

Соберите образы FrankenPHP для amd64 локально:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

Соберите образы FrankenPHP для arm64 локально:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

Соберите образы FrankenPHP с нуля для arm64 и amd64 и отправьте их в Docker Hub:

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## Отладка ошибок сегментации с использованием статических сборок

1. Скачайте отладочную версию бинарного файла FrankenPHP с GitHub или создайте собственную статическую сборку с включённым отладочным режимом:

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. Замените текущую версию `frankenphp` на бинарный файл с включенным отладочным режимом.
3. Запустите FrankenPHP как обычно (или сразу запустите FrankenPHP с GDB: `gdb --args frankenphp run`).
4. Подключитесь к процессу через GDB:

   ```console
   gdb -p `pidof frankenphp`
   ```

5. При необходимости введите `continue` в консоли GDB.
6. Вызовите сбой FrankenPHP.
7. Введите `bt` в консоли GDB.
8. Скопируйте вывод.

## Отладка ошибок сегментации в GitHub Actions

1. Откройте файл `.github/workflows/tests.yml`.
2. Включите режим отладки PHP:

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. Настройте `tmate` для удалённого подключения к контейнеру:

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. Подключитесь к контейнеру.
5. Откройте файл `frankenphp.go`.
6. Включите `cgosymbolizer`:

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. Загрузите модуль: `go get`.
8. В контейнере используйте GDB и другие инструменты:

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. После исправления ошибки откатите все внесенные изменения.

## Настройка среды разработки (WSL/Unix)

### Первоначальная настройка

Следуйте инструкциям по [компиляции из исходников](https://frankenphp.dev/docs/compile/).
Шаги предполагают следующее окружение:

- Go установлен в `/usr/local/go`
- Исходный код PHP клонирован в `~/php-src`
- PHP собран в: `/usr/local/bin/php`
- Исходный код FrankenPHP клонирован в `~/frankenphp`

### Настройка CLion для разработки связующего кода CGO и исходного кода PHP

1. Установите CLion (в хостовой ОС)

   - Скачайте с сайта [JetBrains](https://www.jetbrains.com/clion/download/)
   - Запустите (если вы в Windows, то в WSL):

     ```bash
     clion &>/dev/null
     ```

2. Откройте проект в CLion

   - Откройте CLion → Open → выберите директорию `~/frankenphp`
   - Добавьте цепочку сборки: Settings → Build, Execution, Deployment → Custom Build Targets
   - Выберите любую цель сборки (Build Target) и в разделе `Build` настройте внешний инструмент (External Tool), назвав его, например, go build
   - Создайте скрипт-обертку с именем `go_compile_frankenphp.sh`, который собирает frankenphp

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - В поле Program выберите `go_compile_frankenphp.sh`
   - Оставьте поле Arguments пустым
   - Working Directory: `~/frankenphp/caddy/frankenphp`

3. Настройте цели запуска

   - Перейдите в Run → Edit Configurations
   - Создайте:
     - frankenphp:
       - Type: Native Application
       - Target: выберите созданную вами цель `go build`
       - Executable: `~/frankenphp/caddy/frankenphp/frankenphp`
       - Arguments: аргументы, с которыми вы хотите запустить frankenphp, например `php-cli test.php`

4. Отладка файлов Go из CLion

   - Щелкните правой кнопкой мыши по файлу \*.go в представлении Project слева
   - Override file type → C/C++

   Теперь вы можете ставить точки останова в файлах C, C++ и Go.
   Чтобы получить подсветку синтаксиса для импортов из php-src, возможно, потребуется указать CLion пути включения. Создайте
   файл `compile_flags.txt` в `~/frankenphp` со следующим содержимым:

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### Настройка GoLand для разработки FrankenPHP

Используйте GoLand для основной разработки на Go, но учтите, что его отладчик не может отлаживать код на C.

1. Установите GoLand (в хостовой ОС)

   - Скачайте с сайта [JetBrains](https://www.jetbrains.com/go/download/)

     ```bash
     goland &>/dev/null
     ```

2. Откройте в GoLand

   - Запустите GoLand → Open → выберите директорию `~/frankenphp`

---

### Конфигурация Go

- Выберите Go Build
  - Name `frankenphp`
  - Run kind: Directory
- Directory: `~/frankenphp/caddy/frankenphp`
- Output directory: `~/frankenphp/caddy/frankenphp`
- Working directory: `~/frankenphp/caddy/frankenphp`
- Environment (скорректируйте в соответствии с выводом вашего $(php-config ...)):
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Program arguments: например `php-cli -i`

Чтобы отлаживать файлы C из GoLand

- Щелкните правой кнопкой мыши по файлу \*.c в представлении Project слева
- Override file type → Go

Теперь вы можете ставить точки останова в файлах C, C++ и Go.

---

### Настройка GoLand в Windows

1. Следуйте инструкциям из [раздела о разработке в Windows](#разработка-в-windows)

2. Установите GoLand

   - Скачайте с сайта [JetBrains](https://www.jetbrains.com/go/download/)
   - Запустите GoLand

3. Откройте в GoLand

   - Выберите **Open** → укажите директорию, в которую вы клонировали `frankenphp`

4. Настройте Go Build

   - Перейдите в **Run** → **Edit Configurations**
   - Нажмите **+** и выберите **Go Build**
   - Name: `frankenphp`
   - Run kind: **Directory**
   - Directory: `.\caddy\frankenphp`
   - Output directory: `.\caddy\frankenphp`
   - Working directory: `.\caddy\frankenphp`
   - Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Environment variables: см. [раздел о разработке в Windows](#разработка-в-windows)
   - Program arguments: например `php-server`

---

### Примечания по отладке и интеграции

- Используйте CLion для отладки внутренних компонентов PHP и связующего кода `cgo`
- Используйте GoLand для основной разработки и отладки на Go
- При необходимости FrankenPHP можно добавить как конфигурацию запуска в CLion для совместной отладки C/Go, но подсветка синтаксиса в файлах Go работать не будет

## Дополнительные ресурсы для разработки

- [Встраивание PHP в uWSGI](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [Встраивание PHP в NGINX Unit](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [Встраивание PHP в Go (go-php)](https://github.com/deuill/go-php)
- [Встраивание PHP в Go (GoEmPHP)](https://github.com/mikespook/goemphp)
- [Встраивание PHP в C++](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [Книга "Extending and Embedding PHP" Сары Големан](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [Статья: Что такое TSRMLS_CC?](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [SDL bindings](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Docker-ресурсы

- [Определение файлов bake](https://docs.docker.com/build/customize/bake/file-definition/)
- [Документация по команде `docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## Полезные команды

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## Перевод документации

Чтобы перевести документацию и сайт на новый язык, выполните следующие шаги:

1. Создайте новую директорию с 2-буквенным ISO-кодом языка в папке `docs/`.
2. Скопируйте все `.md` файлы из корня папки `docs/` в новую директорию (всегда используйте английскую версию как основу для перевода, так как она всегда актуальна).
3. Скопируйте файлы `README.md` и `CONTRIBUTING.md` из корневой директории в новую папку.
4. Переведите содержимое файлов, но не изменяйте имена файлов. Не переводите строки, начинающиеся с `> [!`, это специальная разметка GitHub.
5. Создайте Pull Request с переводом.
6. В [репозитории сайта](https://github.com/dunglas/frankenphp-website/tree/main) скопируйте и переведите файлы в папках `content/`, `data/` и `i18n/`.
7. Переведите значения в созданных YAML-файлах.
8. Откройте Pull Request в репозитории сайта.
