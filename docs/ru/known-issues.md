---
title: Известные проблемы FrankenPHP, несовместимые расширения и обходные пути
description: Справочник по ограничениям FrankenPHP, включая неподдерживаемые расширения PHP, особенности musl libc, настройку Docker TLS с 127.0.0.1 и скрипты Composer @php.
---

# Известные проблемы

## Неподдерживаемые расширения PHP

Следующие расширения не совместимы с FrankenPHP:

| Название                                                     | Причина                                                                                 | Альтернативы                                                                                                                                                                    |
| -------------------------------------------------------- | --------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [imap](https://www.php.net/manual/imap.installation.php) | Не является потокобезопасным                                                                         | [javanile/php-imap2](https://github.com/javanile/php-imap2), [webklex/php-imap](https://github.com/Webklex/php-imap), [ImapEngine](https://github.com/DirectoryTree/ImapEngine) |
| [pcov](https://github.com/krakjoe/pcov)                  | Не является потокобезопасным ([SIGSEGV в классическом режиме](https://github.com/krakjoe/pcov/issues/132)) | Собирайте покрытие с помощью SAPI CLI (запускайте PHPUnit/Pest вне FrankenPHP)                                                                                                        |

## Проблемные расширения PHP

Следующие расширения имеют известные ошибки и неожиданное поведение при использовании с FrankenPHP:

| Название                                                                                                                  | Проблема                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| --------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [blackfire](https://docs.blackfire.io/php/integrations/frankenphp#support)                                            | Отслеживание файлов воркерами (`watch`) и горячая перезагрузка (`hot_reload`) не поддерживаются.                                                                                                                                                                                                                                                                                                                            |
| [imagick](https://github.com/Imagick/imagick)                                                                         | Потоки OpenMP ImageMagick конфликтуют с потоками FrankenPHP, вызывая нестабильность и сбои. Смягчить проблему можно, отключив потоки ImageMagick с помощью `\Imagick::setResourceLimit(\Imagick::RESOURCETYPE_THREAD, 1)` или скомпилировав ImageMagick с `--disable-openmp`. OpenMP уже отключен в статических бинарных файлах и официальных пакетах `apt`/`apk`/`rpm`, поэтому затронуты только образы Docker и установки Homebrew. |
| [newrelic](https://docs.newrelic.com/docs/apm/agents/php-agent/getting-started/php-agent-compatibility-requirements/) | Требуется бета-версия FrankenPHP. [Бета-версия FrankenPHP](https://github.com/newrelic/newrelic-php-agent/tree/frankenphp-beta-1) поддерживает ZTS в классическом режиме и режиме воркера. [Запросите доступ к бета-версии](https://github.com/newrelic/newrelic-php-agent/issues/864#issuecomment-4906998302).                                                                                                                                                  |

## Превышение жёсткого лимита памяти PHP останавливает весь сервер

Начиная с PHP 8.2.35, 8.3.36, 8.4.27 и 8.5.12, превышение `memory_limit` больше не останавливает скрипт немедленно: фатальная ошибка "Allowed memory size exhausted" возникает при следующем вызове функции или итерации цикла.
Если скрипт выделяет память за пределы жёсткого лимита до этого, PHP завершает процесс.
Жёсткий лимит по умолчанию составляет двукратный `memory_limit` (или `memory_limit` плюс 1 ГиБ при значении `memory_limit` более 1 ГиБ) и может быть изменён с помощью параметра INI `memory_hard_limit_percent`.

Код, который продолжает выполняться после `memory_limit`, может достичь этого лимита, например, при единичном выделении памяти, превышающем `memory_limit` (таком как `array_merge()` для больших массивов), или при последовательной конкатенации строк.

PHP-FPM теряет только один дочерний процесс.
FrankenPHP обслуживает все запросы из потоков одного процесса, поэтому каждый выполняющийся в данный момент запрос теряется, а сервер останавливается до тех пор, пока не будет перезапущен.
Запускайте FrankenPHP под управлением супервизора, который перезапускает его, например, с помощью политики перезапуска Docker или директивы `Restart=` в systemd (уже настроено в пакетах `deb` и `rpm`).

## get_browser

Функция [get_browser()](https://www.php.net/manual/function.get-browser.php), судя по всему, начинает работать медленно спустя некоторое время. Обходным путем является кэширование результатов по user agent (например, с помощью [APCu](https://www.php.net/manual/book.apcu.php)), так как они статичны.

## Автономный бинарный файл и образы Docker на базе Alpine

Полностью статический бинарный файл и образы Docker на базе Alpine (`dunglas/frankenphp:*-alpine`) используют [musl libc](https://musl.libc.org/) вместо [glibc и сопутствующих библиотек](https://www.etalabs.net/compare_libcs.html) для уменьшения размера исполняемого файла.
Это может привести к некоторым проблемам совместимости.
В частности, флаг glob `GLOB_BRACE` [недоступен](https://www.php.net/manual/function.glob.php).

При возникновении проблем рекомендуется использовать GNU-вариант статического бинарного файла и образы Docker на базе Debian.

## Корневая директория документа (document root) на файловой системе FAT

В Linux файловые системы FAT (`vfat` и `msdos`) игнорируют конечные точки в именах файлов: запрос к `/config.php.` открывает `config.php`, и файловый сервер отправляет его исходный код вместо выполнения.

Храните корневую директорию документов на другой файловой системе, такой как ext4 или XFS. Если это невозможно, отклоняйте такие пути перед `php_server` в вашем `Caddyfile`:

```caddyfile
example.com {
	root /mnt/app/public

	@trailingDots path_regexp (?i)\.php\.+(/|$)
	respond @trailingDots 404

	php_server
}
```

Если для параметра `split` заданы другие расширения, добавьте их в шаблон. Команда `php-server` не имеет эквивалентной опции: используйте вместо неё `Caddyfile`.

## Использование `https://127.0.0.1` с Docker

По умолчанию FrankenPHP генерирует TLS-сертификат для `localhost`.
Это самый простой и рекомендуемый вариант для локальной разработки.

Если вы действительно хотите использовать `127.0.0.1` в качестве хоста, вы можете настроить генерацию сертификата для него, указав имя сервера равным `127.0.0.1`.

К сожалению, при использовании Docker этого недостаточно из-за [его сетевой архитектуры](https://docs.docker.com/network/).
Вы получите ошибку TLS, похожую на `curl: (35) LibreSSL/3.3.6: error:1404B438:SSL routines:ST_CONNECT:tlsv1 alert internal error`.

Если вы используете Linux, решением является использование [драйвера сетевого взаимодействия с хостом](https://docs.docker.com/network/network-tutorial-host/):

```console
docker run \
    -e SERVER_NAME="127.0.0.1" \
    -v $PWD:/app/public \
    --network host \
    dunglas/frankenphp
```

Драйвер сетевого взаимодействия с хостом не поддерживается на Mac и Windows. На этих платформах вам придется самостоятельно определить IP-адрес контейнера и включить его в имена серверов.

Выполните команду `docker network inspect bridge` и найдите ключ `Containers`, чтобы определить последний назначенный IP-адрес в ключе `IPv4Address`, а затем увеличьте его на единицу. Если ни один контейнер не запущен, первым назначенным IP-адресом обычно является `172.17.0.2`.

Затем включите его в переменную окружения `SERVER_NAME`:

```console
docker run \
    -e SERVER_NAME="127.0.0.1, 172.17.0.3" \
    -v $PWD:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

> [!CAUTION]
>
> Обязательно замените `172.17.0.3` на IP-адрес, который будет назначен вашему контейнеру.

Теперь вы должны иметь возможность обратиться к `https://127.0.0.1` с хост-машины.

Если это не так, запустите FrankenPHP в режиме отладки, чтобы попытаться выявить проблему:

```console
docker run \
    -e CADDY_GLOBAL_OPTIONS="debug" \
    -e SERVER_NAME="127.0.0.1" \
    -v $PWD:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Скрипты Composer, ссылающиеся на `@php`

[Скрипты Composer](https://getcomposer.org/doc/articles/scripts.md) могут задействовать бинарный файл PHP для выполнения определенных задач, например, в [проекте Laravel](laravel.md) для запуска `@php artisan package:discover --ansi`. В настоящее время это [завершается неудачей](https://github.com/php/frankenphp/issues/483#issuecomment-1899890915) по двум причинам:

- Composer не знает, как вызывать бинарный файл FrankenPHP;
- Composer может добавлять настройки PHP с помощью флага `-d` в команде, что FrankenPHP пока не поддерживает.

В качестве обходного пути мы можем создать скрипт оболочки в `/usr/local/bin/php`, который удаляет неподдерживаемые параметры и затем вызывает FrankenPHP:

```bash
#!/usr/bin/env bash
# /usr/local/bin/php
args=("$@")
index=0
for i in "$@"
do
    if [ "$i" == "-d" ]; then
        unset 'args[$index]'
        unset 'args[$index+1]'
    fi
    index=$((index+1))
done

/usr/local/bin/frankenphp php-cli "${args[@]}"
```

Затем установите переменную окружения `PHP_BINARY` указывающей на путь к нашему скрипту `php` и запустите Composer:

```console
export PHP_BINARY=/usr/local/bin/php
composer install
```

## Устранение неполадок TLS/SSL со статическими бинарными файлами

При использовании статических бинарных файлов вы можете столкнуться со следующими ошибками, связанными с TLS, например, при отправке электронной почты с использованием STARTTLS:

```text
Unable to connect with STARTTLS: stream_socket_enable_crypto(): SSL operation failed with code 5. OpenSSL Error messages:
error:80000002:system library::No such file or directory
error:80000002:system library::No such file or directory
error:80000002:system library::No such file or directory
error:0A000086:SSL routines::certificate verify failed
```

Поскольку статический бинарный файл не включает в себя TLS-сертификаты, вам необходимо указать OpenSSL путь к вашей локальной установке сертификатов CA.

Изучите вывод функции [`openssl_get_cert_locations()`](https://www.php.net/manual/function.openssl-get-cert-locations.php),
чтобы узнать, где должны быть установлены сертификаты CA, и поместите их в это расположение.

> [!WARNING]
>
> Веб-контекст и контекст CLI могут иметь разные настройки.
> Убедитесь, что вы выполняете `openssl_get_cert_locations()` в соответствующем контексте.

[Сертификаты CA, извлеченные из Mozilla, можно загрузить на сайте cURL](https://curl.se/docs/caextract.html).

Кроме того, многие дистрибутивы, включая Debian, Ubuntu и Alpine, предоставляют пакеты с именем `ca-certificates`, которые содержат эти сертификаты.

Также можно использовать переменные окружения `SSL_CERT_FILE` и `SSL_CERT_DIR`, чтобы подсказать OpenSSL, где искать сертификаты CA:

```console
# Установка переменных окружения для TLS-сертификатов
export SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
export SSL_CERT_DIR=/etc/ssl/certs
```
