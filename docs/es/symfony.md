---
title: Ejecutar Symfony con FrankenPHP (Docker, modo worker, hot reload)
description: Cómo ejecutar una aplicación Symfony con FrankenPHP usando Symfony Docker, una instalación local, el modo worker, hot reload, AssetMapper y X-Sendfile.
---

# Symfony

## Ejecutar Symfony con Symfony Docker

Para los proyectos [Symfony](https://symfony.com), recomendamos usar [Symfony Docker](https://github.com/dunglas/symfony-docker), la configuración Docker oficial de Symfony mantenida por el autor de FrankenPHP. Proporciona un entorno completo basado en Docker con FrankenPHP, HTTPS automático, HTTP/2, HTTP/3 y soporte para el modo worker listo para usar.

## Instalar Symfony con FrankenPHP localmente

Alternativamente, puedes ejecutar tus proyectos Symfony con FrankenPHP desde tu máquina local:

1. [Instala FrankenPHP](../#para-comenzar)
2. Añade la siguiente configuración a un archivo llamado `Caddyfile` en el directorio raíz de tu proyecto Symfony:

   ```caddyfile
   # Caddyfile
   # El nombre de dominio de tu servidor
   localhost

   root public/
   php_server {
   	# Omitir la búsqueda de índices de directorio, Symfony enruta todo a través de index.php
   	try_files {path} index.php
   	# Opcional: habilitar el modo worker para un mejor rendimiento
   	worker ./public/index.php
   }
   ```

   Consulta la [documentación de rendimiento](performance.md) para más optimizaciones.

3. Inicia FrankenPHP desde el directorio raíz de tu proyecto Symfony: `frankenphp run`

## Modo worker de Symfony con FrankenPHP

Desde Symfony 7.4, el modo worker de FrankenPHP está soportado de forma nativa.

Para versiones anteriores, instala el paquete FrankenPHP de [PHP Runtime](https://github.com/php-runtime/runtime):

```console
composer require runtime/frankenphp-symfony
```

Inicia tu servidor de aplicaciones definiendo la variable de entorno `APP_RUNTIME` para usar el runtime de Symfony para FrankenPHP:

```console
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -e APP_RUNTIME=Runtime\\FrankenPhpSymfony\\Runtime \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Obtén más información sobre [el modo worker](worker.md).

### Auditar la compatibilidad con el modo worker

[Igor PHP](https://github.com/igor-php/igor-php) es un linter estático que analiza proyectos Symfony en busca de fugas de estado antes de que causen problemas en producción: servicios que no implementan `ResetInterface`, propiedades con estado que no se reinician, variables estáticas locales mutables, llamadas a `exit()`/`die()` y escrituras en superglobales. Audita el código de tu aplicación, así como los servicios declarados en `vendor/`.

```console
composer require --dev igor-php/igor-php
vendor/bin/igor-php .
```

## Hot reload para Symfony

El hot reloading está habilitado por defecto en [Symfony Docker](https://github.com/dunglas/symfony-docker).

Para usar la función de [hot reload](hot-reload.md) sin Symfony Docker, habilita [Mercure](mercure.md) y añade la subdirectiva `hot_reload` a la directiva `php_server` en tu `Caddyfile`:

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

Luego, añade el siguiente código a tu archivo `templates/base.html.twig`:

```twig
{# templates/base.html.twig #}
{% if app.request.server.has('FRANKENPHP_HOT_RELOAD') %}
    <meta name="frankenphp-hot-reload:url" content="{{ app.request.server.get('FRANKENPHP_HOT_RELOAD') }}">
    <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
    <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
{% endif %}
```

Por último, ejecuta `frankenphp run` desde el directorio raíz de tu proyecto Symfony.

## Precomprimir los activos

El [componente AssetMapper](https://symfony.com/doc/current/frontend/asset_mapper.html) de Symfony puede precomprimir los activos con Brotli y Zstandard durante el despliegue. FrankenPHP (a través de `file_server` de Caddy) puede servir estos archivos precomprimidos directamente, evitando el coste de la compresión al vuelo.

1. Compila y comprime tus activos:

   ```console
   php bin/console asset-map:compile
   ```

2. Actualiza tu `Caddyfile` para servir los activos precomprimidos:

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

La directiva `precompressed` indica a Caddy que busque versiones precomprimidas del archivo solicitado (por ejemplo, `app.css.zst`, `app.css.br`) y las sirva directamente si el cliente lo soporta.

## Servir archivos estáticos grandes (`X-Sendfile`)

FrankenPHP permite [servir archivos estáticos grandes de manera eficiente](x-sendfile.md) después de ejecutar código PHP (para control de acceso, estadísticas, etc.).

Symfony HttpFoundation [soporta esta función de forma nativa](https://symfony.com/doc/current/components/http_foundation.html#serving-files).
Después de [configurar tu `Caddyfile`](x-sendfile.md#configurar-x-accel-redirect-en-el-caddyfile-de-frankenphp), determinará automáticamente el valor correcto para el encabezado `X-Accel-Redirect` y lo añadirá a la respuesta:

```php
use Symfony\Component\HttpFoundation\BinaryFileResponse;

BinaryFileResponse::trustXSendfileTypeHeader();
$response = new BinaryFileResponse(__DIR__.'/../private-files/file.txt');

// ...
```

## Aplicaciones Symfony como binarios autónomos

Usando [la función de incrustación de aplicaciones de FrankenPHP](embed.md), es posible distribuir aplicaciones
Symfony como binarios autónomos.

Sigue estos pasos para preparar y empaquetar tu aplicación Symfony:

1. Prepara tu aplicación:

   ```console
   # Exportar el proyecto para deshacerse de .git/, etc.
   mkdir $TMPDIR/my-prepared-app
   git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
   cd $TMPDIR/my-prepared-app

   # Establecer las variables de entorno adecuadas
   echo APP_ENV=prod > .env.local
   echo APP_DEBUG=0 >> .env.local

   # Eliminar las pruebas y otros archivos innecesarios para ahorrar espacio
   # Alternativamente, añade estos archivos con el atributo export-ignore en tu archivo .gitattributes
   rm -Rf tests/

   # Instalar las dependencias
   composer install --ignore-platform-reqs --no-dev -a

   # Optimizar .env
   composer dump-env prod
   ```

2. Crea un archivo llamado `static-build.Dockerfile` en el repositorio de tu aplicación:

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # Si quieres ejecutar el binario en sistemas musl-libc, usa static-builder-musl en su lugar

   # Copiar tu aplicación
   WORKDIR /go/src/app/dist/app
   COPY . .

   # Compilar el binario estático
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > Algunos archivos `.dockerignore` (por ejemplo, el [`.dockerignore` predeterminado de Symfony Docker](https://github.com/dunglas/symfony-docker/blob/main/.dockerignore))
   > ignorarán el directorio `vendor/` y los archivos `.env`. Asegúrate de ajustar o eliminar el archivo `.dockerignore` antes de la compilación.

3. Compila:

   ```console
   docker build -t static-symfony-app -f static-build.Dockerfile .
   ```

4. Extrae el binario:

   ```console
   docker cp $(docker create --name static-symfony-app-tmp static-symfony-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-symfony-app-tmp
   ```

5. Inicia el servidor:

   ```console
   ./my-app php-server
   ```

Obtén más información sobre las opciones disponibles y cómo compilar binarios para otros sistemas operativos en la documentación de [incrustación de aplicaciones](embed.md).
