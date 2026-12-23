# FrankenPHP: современный сервер приложений для PHP

<h1 align="center"><a href="https://frankenphp.dev"><img src="../../frankenphp.png" alt="FrankenPHP" width="600"></a></h1>

**FrankenPHP** — это современный сервер приложений для PHP, построенный на базе веб-сервера [Caddy](https://caddyserver.com/).

FrankenPHP добавляет новые возможности вашим PHP-приложениям благодаря следующим функциям: [_Early Hints_](https://frankenphp.dev/docs/early-hints/), [Worker режим](https://frankenphp.dev/docs/worker/), [Real-time режим](https://frankenphp.dev/docs/mercure/), [горячая перезагрузка](https://frankenphp.dev/docs/hot-reload/), автоматическая поддержка HTTPS, HTTP/2 и HTTP/3...

FrankenPHP совместим с любыми PHP-приложениями и значительно ускоряет ваши проекты на Laravel и Symfony благодаря их официальной поддержке в worker режиме.

FrankenPHP также может использоваться как автономная Go-библиотека для встраивания PHP в любое приложение с использованием `net/http`.

[**Узнайте больше** на сайте _frankenphp.dev_](https://frankenphp.dev) или из этой презентации:

<a href="https://dunglas.dev/2022/10/frankenphp-the-modern-php-app-server-written-in-go/"><img src="https://dunglas.dev/wp-content/uploads/2022/10/frankenphp.png" alt="Slides" width="600"></a>

## Начало работы

### Скрипт установки

В Linux и macOS скопируйте и выполните эту команду в терминале, чтобы автоматически установить подходящую версию для вашей платформы:

```console
curl https://frankenphp.dev/install.sh | sh
```

В Windows выполните в PowerShell:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

### Автономный бинарный файл

Мы предоставляем бинарные файлы FrankenPHP для Linux, macOS (Apple Silicon) и Windows,
включающие [PHP 8.5](https://www.php.net/releases/8.5/).

Бинарные файлы для Linux скомпонованы статически, поэтому их можно использовать в любом дистрибутиве Linux без установки зависимостей. Бинарные файлы для macOS также самодостаточны.
Они содержат большинство популярных PHP‑расширений.
Архивы для Windows содержат официальный бинарный файл PHP для Windows.

[Скачать FrankenPHP](https://github.com/php/frankenphp/releases)

Бинарные файлы последнего релиза пересобираются ежедневно, чтобы включать исправления безопасности PHP. См. [как проверить их и закрепить версию](https://frankenphp.dev/docs/production/#обновления-автономных-бинарных-файлов).

### Пакеты rpm

Наши мейнтейнеры предлагают rpm‑пакеты для всех систем с `dnf`. Для установки выполните:

```console
sudo dnf install https://rpm.henderkes.com/static-php-1-0.noarch.rpm
sudo dnf module enable php-zts:static-8.5 # доступны 8.2-8.5
sudo dnf install frankenphp
```

**Установка расширений:** `sudo dnf install php-zts-<extension>`

Для расширений, недоступных по умолчанию, используйте [PIE](https://github.com/php/pie):

```console
sudo dnf install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Пакеты deb

Наши мейнтейнеры предлагают deb‑пакеты для всех систем с `apt`. Для установки выполните:

```console
VERSION=85 # доступны 82-85
sudo curl https://pkg.henderkes.com/api/packages/${VERSION}/debian/repository.key -o /etc/apt/keyrings/static-php${VERSION}.asc
echo "deb [signed-by=/etc/apt/keyrings/static-php${VERSION}.asc] https://pkg.henderkes.com/api/packages/${VERSION}/debian php-zts main" | sudo tee -a /etc/apt/sources.list.d/static-php${VERSION}.list
sudo apt update
sudo apt install frankenphp
```

**Установка расширений:** `sudo apt install php-zts-<extension>`

Для расширений, недоступных по умолчанию, используйте [PIE](https://github.com/php/pie):

```console
sudo apt install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Пакеты apk

Наши мейнтейнеры предлагают apk‑пакеты для всех систем с `apk`. Для установки выполните:

```console
VERSION=85 # доступны 82-85
echo "https://pkg.henderkes.com/api/packages/${VERSION}/alpine/main/php-zts" | sudo tee -a /etc/apk/repositories
KEYFILE=$(curl -sJOw '%{filename_effective}' https://pkg.henderkes.com/api/packages/${VERSION}/alpine/key)
sudo mv ${KEYFILE} /etc/apk/keys/ &&
sudo apk update &&
sudo apk add frankenphp
```

**Установка расширений:** `sudo apk add php-zts-<extension>`

Для расширений, недоступных по умолчанию, используйте [PIE](https://github.com/php/pie):

```console
sudo apk add pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Homebrew

FrankenPHP также доступен как пакет [Homebrew](https://brew.sh) для macOS и Linux.

```console
brew install dunglas/frankenphp/frankenphp
```

**Установка расширений:** Используйте [PIE](https://github.com/php/pie).

### Использование

Для запуска содержимого текущего каталога выполните:

```console
frankenphp php-server
```

Также можно запускать CLI‑скрипты:

```console
frankenphp php-cli /path/to/your/script.php
```

Для пакетов deb и rpm можно также запустить сервис systemd:

```console
sudo systemctl start frankenphp
```

### Docker

Также доступны [Docker-образы](https://frankenphp.dev/docs/docker/):

```console
docker run -v .:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Перейдите по адресу `https://localhost` и наслаждайтесь!

> [!TIP]
>
> Не используйте `https://127.0.0.1`. Используйте `https://localhost` и примите самоподписанный сертификат.
> Чтобы изменить используемый домен, настройте [переменную окружения `SERVER_NAME`](config.md#переменные-окружения).

## Документация

- [Классический режим](https://frankenphp.dev/docs/classic/)
- [Worker режим](https://frankenphp.dev/docs/worker/)
- [Переход с Nginx/PHP-FPM](https://frankenphp.dev/docs/migrate/)
- [Поддержка Early Hints (103 HTTP статус код)](https://frankenphp.dev/docs/early-hints/)
- [Real-time режим](https://frankenphp.dev/docs/mercure/)
- [Логирование](https://frankenphp.dev/docs/logging/)
- [Горячая перезагрузка](https://frankenphp.dev/docs/hot-reload/)
- [Эффективное обслуживание больших статических файлов](https://frankenphp.dev/docs/x-sendfile/)
- [Конфигурация](https://frankenphp.dev/docs/config/)
- [Написание PHP-расширений на Go](https://frankenphp.dev/docs/extensions/)
- [Docker-образы](https://frankenphp.dev/docs/docker/)
- [Деплой в продакшен](https://frankenphp.dev/docs/production/)
- [Оптимизация производительности](https://frankenphp.dev/docs/performance/)
- [Создание **автономных** самоисполняемых PHP-приложений](https://frankenphp.dev/docs/embed/)
- [Создание статических бинарных файлов](https://frankenphp.dev/docs/static/)
- [Компиляция из исходников](https://frankenphp.dev/docs/compile/)
- [Наблюдаемость](https://frankenphp.dev/docs/observability/)
- [Интеграция с WordPress](https://frankenphp.dev/docs/wordpress/)
- [Интеграция с Symfony](https://frankenphp.dev/docs/symfony/)
- [Интеграция с Laravel](https://frankenphp.dev/docs/laravel/)
- [Интеграция с Yii3](https://frankenphp.dev/docs/yii3/)
- [Известные проблемы](https://frankenphp.dev/docs/known-issues/)
- [Демо-приложение (Symfony) и бенчмарки](https://github.com/dunglas/frankenphp-demo)
- [Использование как библиотеки Go](https://frankenphp.dev/docs/library/)
- [Документация Go-библиотеки](https://pkg.go.dev/github.com/dunglas/frankenphp)
- [Участие в проекте и отладка](https://frankenphp.dev/docs/contributing/)
- [Внутреннее устройство (обзор архитектуры)](internals.md)

## Примеры и шаблоны

- [Symfony](https://frankenphp.dev/docs/symfony/)
- [API Platform](https://api-platform.com/docs/symfony)
- [Laravel](https://frankenphp.dev/docs/laravel/)
- [Yii3](https://frankenphp.dev/docs/yii3/)
- [Sulu](https://sulu.io/blog/running-sulu-with-frankenphp)
- [WordPress](https://github.com/StephenMiracle/frankenwp)
- [Drupal](https://github.com/dunglas/frankenphp-drupal)
- [Joomla](https://github.com/alexandreelise/frankenphp-joomla)
- [TYPO3](https://github.com/ochorocho/franken-typo3)
- [Magento2](https://github.com/ekino/frankenphp-magento2)
- [WoltLab Suite](https://github.com/SoftCreatRMedia/frankenphp-woltlab-suite)
