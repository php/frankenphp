---
title: Запуск Symfony с FrankenPHP (Docker, режим воркера, горячая перезагрузка)
description: Как запустить приложение Symfony с FrankenPHP, используя Symfony Docker, локальную установку, режим воркера, горячую перезагрузку, AssetMapper и X-Sendfile.
---

# Symfony

## Запуск Symfony с помощью Symfony Docker

Для проектов [Symfony](https://symfony.com) мы рекомендуем использовать [Symfony Docker](https://github.com/dunglas/symfony-docker), официальную Docker-конфигурацию Symfony, поддерживаемую автором FrankenPHP. Она предоставляет полноценное окружение на базе Docker с FrankenPHP, автоматическим HTTPS, HTTP/2, HTTP/3 и поддержкой режима воркера «из коробки».

## Локальная установка Symfony с FrankenPHP

В качестве альтернативы вы можете запускать свои проекты Symfony с FrankenPHP на локальной машине:

1. [Установите FrankenPHP](README.md#начало-работы)
2. Добавьте следующую конфигурацию в файл с именем `Caddyfile` в корневой директории вашего проекта Symfony:

   ```caddyfile
   # Caddyfile
   # Доменное имя вашего сервера
   localhost

   root public/
   php_server {
   	# Пропустить поиск индексов директорий, Symfony направляет все запросы через index.php
   	try_files {path} index.php
   	# Опционально: включить режим воркера для лучшей производительности
   	worker ./public/index.php
   }
   ```

   Другие способы оптимизации см. в [документации по производительности](performance.md).

3. Запустите FrankenPHP из корневой директории вашего проекта Symfony: `frankenphp run`

## Режим воркера Symfony с FrankenPHP

Начиная с Symfony 7.4, режим воркера FrankenPHP поддерживается нативно.

Для более старых версий установите пакет FrankenPHP из [PHP Runtime](https://github.com/php-runtime/runtime):

```console
composer require runtime/frankenphp-symfony
```

Запустите сервер приложений, определив переменную окружения `APP_RUNTIME`, чтобы использовать FrankenPHP Symfony Runtime:

```console
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -e APP_RUNTIME=Runtime\\FrankenPhpSymfony\\Runtime \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Подробнее о [режиме воркера](worker.md).

### Проверка совместимости с режимом воркера

[Igor PHP](https://github.com/igor-php/igor-php) представляет собой статический линтер, который ищет в проектах Symfony утечки состояния до того, как они проявятся в продакшене: сервисы без `ResetInterface`, свойства с состоянием, которые не сбрасываются, изменяемые локальные статические переменные, вызовы `exit()`/`die()` и запись в суперглобальные переменные. Он проверяет как код вашего приложения, так и сервисы, объявленные в `vendor/`.

```console
composer require --dev igor-php/igor-php
vendor/bin/igor-php .
```

## Горячая перезагрузка для Symfony

Горячая перезагрузка включена по умолчанию в [Symfony Docker](https://github.com/dunglas/symfony-docker).

Чтобы использовать [горячую перезагрузку](hot-reload.md) без Symfony Docker, включите [Mercure](mercure.md) и добавьте поддирективу `hot_reload` в директиву `php_server` в вашем `Caddyfile`:

```caddyfile
localhost

mercure {
	anonymous
}

root public/
php_server {
	hot_reload
	worker ./public/index.php
}
```

Затем добавьте следующий код в файл `templates/base.html.twig`:

```twig
{# templates/base.html.twig #}
{% if app.request.server.has('FRANKENPHP_HOT_RELOAD') %}
    <meta name="frankenphp-hot-reload:url" content="{{ app.request.server.get('FRANKENPHP_HOT_RELOAD') }}">
    <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
    <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
{% endif %}
```

Наконец, выполните `frankenphp run` из корневой директории вашего проекта Symfony.

## Предварительное сжатие ресурсов

[Компонент AssetMapper](https://symfony.com/doc/current/frontend/asset_mapper.html) из Symfony может предварительно сжимать ресурсы с помощью Brotli и Zstandard во время развертывания. FrankenPHP (через `file_server` из Caddy) может напрямую отдавать эти предварительно сжатые файлы, избегая накладных расходов на сжатие «на лету».

1. Скомпилируйте и сожмите ресурсы:

   ```console
   php bin/console asset-map:compile
   ```

2. Обновите ваш `Caddyfile`, чтобы отдавать предварительно сжатые ресурсы:

   ```caddyfile
   # Caddyfile
   localhost

   root public/

   handle /assets/* {
   	file_server {
   		precompressed zstd br gzip
   	}
   }

   php_server {
   	worker ./public/index.php
   }
   ```

Директива `precompressed` указывает Caddy искать предварительно сжатые версии запрашиваемого файла (например, `app.css.zst`, `app.css.br`) и отдавать их напрямую, если клиент это поддерживает.

## Обслуживание больших статических файлов (`X-Sendfile`)

FrankenPHP поддерживает [эффективное обслуживание больших статических файлов](x-sendfile.md) после выполнения PHP-кода (для контроля доступа, статистики и т. д.).

Symfony HttpFoundation [нативно поддерживает эту функцию](https://symfony.com/doc/current/components/http_foundation.html#serving-files).
После [настройки `Caddyfile`](x-sendfile.md#настройка-x-accel-redirect-в-caddyfile-frankenphp) он автоматически определит правильное значение заголовка `X-Accel-Redirect` и добавит его в ответ:

```php
use Symfony\Component\HttpFoundation\BinaryFileResponse;

BinaryFileResponse::trustXSendfileTypeHeader();
$response = new BinaryFileResponse(__DIR__.'/../private-files/file.txt');

// ...
```

## Приложения Symfony как автономные бинарные файлы

Используя [возможность встраивания приложений в FrankenPHP](embed.md), можно распространять приложения Symfony
как автономные бинарные файлы.

Следуйте этим шагам, чтобы подготовить и упаковать ваше приложение Symfony:

1. Подготовьте приложение:

   ```console
   # Экспортировать проект, чтобы избавиться от .git/ и т. д.
   mkdir $TMPDIR/my-prepared-app
   git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
   cd $TMPDIR/my-prepared-app

   # Установить соответствующие переменные окружения
   echo APP_ENV=prod > .env.local
   echo APP_DEBUG=0 >> .env.local

   # Удалить тесты и другие ненужные файлы для экономии места
   # Либо добавьте эти файлы с атрибутом export-ignore в ваш файл .gitattributes
   rm -Rf tests/

   # Установить зависимости
   composer install --ignore-platform-reqs --no-dev -a

   # Оптимизировать .env
   composer dump-env prod
   ```

2. Создайте файл с именем `static-build.Dockerfile` в репозитории вашего приложения:

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # Если вы планируете запускать бинарный файл на системах с musl-libc, используйте static-builder-musl

   # Скопировать приложение
   WORKDIR /go/src/app/dist/app
   COPY . .

   # Собрать статический бинарный файл
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > Некоторые файлы `.dockerignore` (например, стандартный [`.dockerignore` из Symfony Docker](https://github.com/dunglas/symfony-docker/blob/main/.dockerignore))
   > игнорируют директорию `vendor/` и файлы `.env`. Обязательно скорректируйте или удалите файл `.dockerignore` перед сборкой.

3. Соберите:

   ```console
   docker build -t static-symfony-app -f static-build.Dockerfile .
   ```

4. Извлеките бинарный файл:

   ```console
   docker cp $(docker create --name static-symfony-app-tmp static-symfony-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-symfony-app-tmp
   ```

5. Запустите сервер:

   ```console
   ./my-app php-server
   ```

Узнайте больше о доступных опциях и о том, как собирать бинарные файлы для других ОС, в документации по [встраиванию приложений](embed.md).
