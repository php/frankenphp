---
title: Деплой FrankenPHP в продакшен
description: Разверните PHP-приложение в продакшене с помощью FrankenPHP и Docker Compose на одном Linux-сервере, включая TLS, обратный прокси и конфигурации с несколькими узлами, или нативно в Windows.
---

# Деплой в продакшен

В этом руководстве мы рассмотрим, как развернуть PHP-приложение на одном сервере с использованием Docker Compose.

Если вы используете Symfony, рекомендуется прочитать раздел "[Deploy in production](https://github.com/dunglas/symfony-docker/blob/main/docs/production.md)" документации проекта Symfony Docker (в котором используется FrankenPHP).

Если вы используете API Platform (который также использует FrankenPHP), ознакомьтесь с [документацией по развертыванию этого фреймворка](https://api-platform.com/docs/deployment/).

## Подготовка приложения

Сначала создайте файл `Dockerfile` в корневой директории вашего PHP-проекта:

```dockerfile
FROM dunglas/frankenphp

# Убедитесь, что вы заменили "your-domain-name.example.com" на ваше доменное имя
ENV SERVER_NAME=your-domain-name.example.com
# Если вы хотите отключить HTTPS, используйте это значение вместо:
#ENV SERVER_NAME=:80

# Если ваш проект не использует директорию "public" в качестве корневой веб-директории, вы можете указать её здесь:
# ENV SERVER_ROOT=web/

# Включите настройки PHP для продакшена
RUN mv "$PHP_INI_DIR/php.ini-production" "$PHP_INI_DIR/php.ini"

# Скопируйте PHP-файлы вашего проекта в публичную директорию
COPY . /app/public
# Если вы используете Symfony или Laravel, вам нужно скопировать весь проект вместо этого:
#COPY . /app
```

Ознакомьтесь с разделом "[Создание кастомных Docker-образов](docker.md)" для получения дополнительных подробностей и опций, а также чтобы узнать, как настроить конфигурацию, установить PHP-расширения и модули Caddy.

Если ваш проект использует Composer, убедитесь, что он включён в Docker-образ, и установите все зависимости.

Затем добавьте файл `compose.yaml`:

```yaml
# compose.yaml
services:
  php:
    image: dunglas/frankenphp
    restart: always
    ports:
      - "80:80" # HTTP
      - "443:443" # HTTPS
      - "443:443/udp" # HTTP/3
    volumes:
      - caddy_data:/data
      - caddy_config:/config

# Тома, необходимые для сертификатов и конфигурации Caddy
volumes:
  caddy_data:
  caddy_config:
```

> [!NOTE]
>
> Примеры выше предназначены для использования в продакшене.
> В процессе разработки вы можете захотеть использовать том, другую конфигурацию PHP и другое значение для переменной окружения `SERVER_NAME`.
>
> Посмотрите проект [Symfony Docker](https://github.com/dunglas/symfony-docker) (который использует FrankenPHP) для более сложного примера с использованием мультистейдж-образов, Composer, дополнительных PHP-расширений и т.д.

Наконец, если вы используете Git, закоммитьте эти файлы и отправьте их в репозиторий.

## Подготовка сервера

Для деплоя вашего приложения в продакшен вам потребуется сервер. В этом руководстве мы будем использовать виртуальную машину, предоставляемую DigitalOcean, но подойдёт любой Linux-сервер.
Если у вас уже есть Linux-сервер с установленным Docker, вы можете сразу перейти к разделу [Настройка доменного имени](#настройка-доменного-имени).

В противном случае, используйте [эту партнерскую ссылку DigitalOcean](https://m.do.co/c/5d8aabe3ab80), чтобы получить $200 бесплатных кредитов, создайте аккаунт, затем нажмите "Create a Droplet".
Затем, нажмите на вкладку "Marketplace" в разделе "Choose an image" и найдите приложение "Docker". Это автоматически подготовит сервер Ubuntu с уже установленными последними версиями Docker и Docker Compose!

Для целей тестирования будет достаточно самых дешевых тарифных планов.
Для реального использования в продакшене вам, вероятно, захочется выбрать тарифный план из раздела "general purpose", соответствующий вашим потребностям.

![Деплой FrankenPHP на DigitalOcean с Docker](../digitalocean-droplet.png)

Вы можете оставить остальные настройки по умолчанию или изменить их в соответствии с вашими потребностями. Не забудьте добавить свой SSH-ключ или создать пароль, затем нажмите кнопку "Finalize and create".

Затем подождите несколько секунд, пока ваш Droplet будет подготавливаться. Когда ваш Droplet будет готов, используйте SSH для подключения:

```console
ssh root@<droplet-ip>
```

## Настройка доменного имени

В большинстве случаев вам потребуется связать доменное имя с вашим сайтом.
Если у вас еще нет доменного имени, вам придется приобрести его через регистратора.

Затем создайте DNS-запись типа `A` для вашего доменного имени, указывающую на IP-адрес вашего сервера:

```dns
your-domain-name.example.com.  IN  A     207.154.233.113
```

Пример настройки через сервис DigitalOcean Domains ("Networking" > "Domains"):

![Настройка DNS в DigitalOcean](../digitalocean-dns.png)

> [!NOTE]
>
> Let's Encrypt, сервис, используемый FrankenPHP по умолчанию для автоматической генерации TLS-сертификатов, не поддерживает использование IP-адресов напрямую. Использование доменного имени является обязательным для работы с Let's Encrypt.

## Деплой FrankenPHP с помощью Docker Compose

Скопируйте ваш проект на сервер с помощью `git clone`, `scp` или любого другого подходящего инструмента.
Если вы используете GitHub, вы можете использовать [ключ развертывания](https://docs.github.com/en/free-pro-team@latest/developers/overview/managing-deploy-keys#deploy-keys). Ключи развертывания также [поддерживаются GitLab](https://docs.gitlab.com/ee/user/project/deploy_keys/).

Пример с использованием Git:

```console
git clone git@github.com:<username>/<project-name>.git
```

Перейдите в директорию, содержащую ваш проект (`<project-name>`), и запустите приложение в production-режиме:

```console
docker compose up --wait
```

Ваш сервер запущен и работает, и HTTPS-сертификат был автоматически сгенерирован для вас. Перейдите на `https://your-domain-name.example.com` и наслаждайтесь!

> [!CAUTION]
>
> Docker может использовать слой кэша, убедитесь, что вы используете правильную сборку для каждого развертывания, или пересоберите ваш проект с опцией `--no-cache`, чтобы избежать проблем с кэшированием.

## Запуск за обратным прокси

Если FrankenPHP работает за обратным прокси-сервером или балансировщиком нагрузки (например, Nginx, AWS ELB, Google Cloud LB),
вы должны настроить [глобальную опцию `trusted_proxies`](https://caddyserver.com/docs/caddyfile/options#trusted-proxies) в вашем Caddyfile,
чтобы Caddy доверял входящим заголовкам `X-Forwarded-*`:

```caddyfile
{
	servers {
		trusted_proxies static <your-IPs>
	}
}
```

Замените `<your-IPs>` на фактические диапазоны IP-адресов вашего прокси, если это необходимо.

Кроме того, ваш PHP-фреймворк также должен быть настроен на доверие прокси.
Например, установите [переменную окружения `TRUSTED_PROXIES`](https://symfony.com/doc/current/deployment/proxies.html) для Symfony
или [middleware `trustedproxies`](https://laravel.com/docs/requests#configuring-trusted-proxies) для Laravel.

Без обеих этих конфигураций заголовки, такие как `X-Forwarded-For` и `X-Forwarded-Proto`, будут игнорироваться,
что может вызвать проблемы, такие как некорректное определение HTTPS или неверные IP-адреса клиентов.

## Деплой на несколько узлов

Если вы хотите развернуть ваше приложение на кластере машин, вы можете использовать [Docker Swarm](https://docs.docker.com/engine/swarm/stack-deploy/),
который совместим с предоставленными Compose-файлами.
Для развертывания на Kubernetes ознакомьтесь с [Helm-чартом, поставляемым с API Platform](https://api-platform.com/docs/deployment/kubernetes/), который использует FrankenPHP.

## Деплой на macOS

FrankenPHP также работает нативно на macOS.

Установите его с помощью [Homebrew](https://brew.sh):

```console
brew install dunglas/frankenphp/frankenphp
```

Чтобы запустить FrankenPHP в фоновом режиме и автоматически запускать его при загрузке системы, используйте [`brew services`](https://github.com/Homebrew/homebrew-services):

```console
brew services start dunglas/frankenphp/frankenphp
```

Сервис запускает FrankenPHP с файлом конфигурации, расположенным в `$(brew --prefix)/etc/Caddyfile`.

## Деплой в Windows

FrankenPHP работает нативно в Windows с полной поддержкой [режима воркера](worker.md) и [горячей перезагрузки](hot-reload.md).

Чтобы установить его, выполните в PowerShell:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

Также можно [скачать архив для Windows со страницы релизов](https://github.com/php/frankenphp/releases).
Он содержит исполняемый файл FrankenPHP, а также официальный бинарный файл PHP для Windows.

Чтобы запустить FrankenPHP в фоновом режиме и автоматически запускать его при загрузке системы, зарегистрируйте его как службу Windows.
Как [рекомендует документация Caddy](https://caddyserver.com/docs/running#windows-service), используйте [WinSW](https://github.com/winsw/winsw):

1. Скачайте [последнюю версию WinSW](https://github.com/winsw/winsw/releases) под именем `frankenphp-service.exe` в директорию, содержащую `frankenphp.exe`
2. В той же директории создайте файл `frankenphp-service.xml`:

   ```xml
   <service>
     <id>frankenphp</id>
     <name>FrankenPHP</name>
     <description>The modern PHP app server (https://frankenphp.dev)</description>
     <executable>%BASE%\frankenphp.exe</executable>
     <arguments>run --config %BASE%\Caddyfile</arguments>
     <log mode="roll-by-time">
       <pattern>yyyy-MM-dd</pattern>
     </log>
   </service>
   ```

3. Установите и запустите службу:

   ```powershell
   .\frankenphp-service.exe install
   .\frankenphp-service.exe start
   ```

Службы Windows нельзя перезагрузить. Чтобы плавно применить изменения конфигурации без перезапуска службы, выполните:

```powershell
.\frankenphp.exe reload --config Caddyfile
```

## Обновления автономных бинарных файлов

Чтобы доставлять исправления безопасности PHP и библиотек, не дожидаясь нового релиза FrankenPHP, бинарные файлы, прикрепленные к последнему релизу, пересобираются каждый день
(в полночь UTC для Linux и macOS, в 8 утра UTC для Windows) и заменяют предыдущие под тем же именем.
Поэтому их контрольные суммы меняются день ото дня. Бинарные файлы, прикрепленные к более старым релизам, не пересобираются.

Чтобы узнать, какую версию PHP содержит бинарный файл, выполните:

```console
frankenphp version
```

Каждый бинарный файл подписан с помощью [аттестации артефактов GitHub](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations).
Чтобы проверить, что бинарный файл был собран в CI FrankenPHP, независимо от дня его скачивания, используйте [GitHub CLI](https://cli.github.com):

```console
gh attestation verify frankenphp-linux-x86_64 --repo php/frankenphp
```

Если для развертывания вам нужен бинарный файл, воспроизводимый байт в байт (например, чтобы закрепить его контрольную сумму), не скачивайте его со страницы релизов во время развертывания.
Вместо этого храните проверенную копию в собственном репозитории артефактов или используйте [Docker-образы](docker.md), закрепленные по дайджесту (`dunglas/frankenphp@sha256:...`).
