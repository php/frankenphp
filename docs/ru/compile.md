---
title: Компиляция FrankenPHP из исходников с линковкой libphp.so
description: Сборка FrankenPHP из исходников на Linux, macOS, FreeBSD и Windows, с линковкой PHP в качестве динамической библиотеки через xcaddy или go build, а также добавление пользовательских модулей Caddy и расширений.
---

# Компиляция из исходников

В этом документе объясняется, как создать бинарный файл FrankenPHP, который будет загружать PHP в качестве динамической библиотеки.
Это рекомендуемый способ.

В качестве альтернативы можно создать [полностью или преимущественно статичные сборки](static.md).

> [!NOTE]
>
> Для компиляции FrankenPHP в Windows обратитесь к [разделу разработки под Windows в документации для контрибьюторов](https://frankenphp.dev/docs/contributing/#windows-development).

## Установка PHP

FrankenPHP совместим с PHP 8.2 и выше.

Поддерживаются только [версии PHP, поддерживаемые проектом PHP](https://www.php.net/supported-versions.php), и только их последние патч-релизы: PHP выпускает исправления ошибок и безопасности в новых патч-релизах.

### С помощью Homebrew (Linux и Mac)

Самый простой способ установить версию libphp, совместимую с FrankenPHP — использовать ZTS-пакеты, предоставляемые [Homebrew PHP](https://github.com/shivammathur/homebrew-php).

Сначала, если это еще не сделано, установите [Homebrew](https://brew.sh).

Затем установите ZTS-вариант PHP, Brotli (опционально, для поддержки сжатия) и watcher (опционально, для отслеживания изменений файлов):

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### Путем компиляции PHP

В качестве альтернативы вы можете скомпилировать PHP из исходников с параметрами, необходимыми для FrankenPHP, выполнив следующие шаги.

Сначала [получите исходный код PHP](https://www.php.net/downloads.php) и распакуйте его:

```console
tar xf php-*
cd php-*/
```

Затем запустите скрипт `configure` с опциями, необходимыми для вашей платформы.
Следующие флаги `./configure` являются обязательными, но вы можете добавить другие, например, для компиляции расширений или дополнительных функций.

#### Linux и FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

Используйте пакетный менеджер [Homebrew](https://brew.sh/) для установки обязательных и опциональных зависимостей:

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

Затем запустите скрипт configure:

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### Компиляция PHP

Наконец, скомпилируйте и установите PHP:

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## Установка опциональных зависимостей

Некоторые функции FrankenPHP зависят от опциональных системных зависимостей, которые должны быть установлены.
В качестве альтернативы эти функции можно отключить, передав теги сборки компилятору Go.

| Функция                                | Зависимость                                                                                                  | Тег сборки для отключения |
| -------------------------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------- |
| Сжатие Brotli                          | [Brotli](https://github.com/google/brotli)                                                                   | nobrotli                  |
| Перезапуск воркеров при изменении файлов | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                        | nowatcher                 |
| [Mercure](mercure.md)                  | [Библиотека Mercure Go](https://pkg.go.dev/github.com/dunglas/mercure) (устанавливается автоматически, лицензия AGPL) | nomercure                 |

## Компиляция приложения на Go

Теперь вы можете собрать итоговый бинарный файл.

### Использование xcaddy

Рекомендуемый способ — использовать [xcaddy](https://github.com/caddyserver/xcaddy) для компиляции FrankenPHP.
`xcaddy` также упрощает добавление [пользовательских модулей Caddy](https://caddyserver.com/docs/modules/) и расширений FrankenPHP:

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
    # Добавьте дополнительные модули Caddy и расширения FrankenPHP здесь
    # опционально, если вы хотите выполнить сборку из исходников frankenphp:
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

Для сборки без Brotli добавьте `nobrotli` в `XCADDY_GO_BUILD_FLAGS` и удалите
`--with github.com/dunglas/caddy-cbrotli` из команды выше.
Этот тег сборки отключает поддержку Brotli в FrankenPHP, но не удаляет явно включенные модули Caddy.
Сохранение модуля `caddy-cbrotli` по-прежнему требует библиотеку Brotli, даже при использовании `nobrotli`.

> [!TIP]
>
> Если вы используете musl libc (по умолчанию в Alpine Linux) и Symfony,
> вам может потребоваться увеличить размер стека по умолчанию.
> В противном случае вы можете получить ошибки вроде `PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression`
>
> Для этого измените значение переменной окружения `XCADDY_GO_BUILD_FLAGS` примерно следующим образом:
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> (измените значение размера стека в соответствии с потребностями вашего приложения).

### Без xcaddy

В качестве альтернативы можно скомпилировать FrankenPHP без `xcaddy`, используя команду `go` напрямую:

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

Для сборки без Brotli добавьте `nobrotli` в список `-tags` выше.
Это также исключает модуль Brotli Caddy, импортируемый встроенной командой, поэтому библиотека Brotli не требуется.
