---
title: Migrar de Nginx y PHP-FPM a FrankenPHP
description: Guía paso a paso para migrar una aplicación PHP de una pila Nginx más PHP-FPM a FrankenPHP, que cubre Caddyfile, php.ini, hilos y Docker.
---

# Migrar desde Nginx/PHP-FPM

FrankenPHP reemplaza tanto tu servidor web (Nginx, Apache) como PHP-FPM con un único binario.
Esta guía cubre una migración básica para una aplicación PHP típica.

## Diferencias clave

| Configuración de PHP-FPM                    | Equivalente en FrankenPHP                                                     |
| ------------------------------------------- | ----------------------------------------------------------------------------- |
| Nginx/Apache + PHP-FPM                      | Un único binario `frankenphp`                                                 |
| Configuración del pool en `php-fpm.conf`    | [Opción global `frankenphp`](config.md#configuración-de-caddyfile)            |
| Bloque `server {}` de Nginx                 | Bloque de sitio del `Caddyfile`                                               |
| `php_value` / `php_admin_value`             | [Directiva `php_ini` del Caddyfile](config.md#configuración-de-php)           |
| `pm = static` / `pm.max_children`           | `num_threads`                                                                 |
| `pm = dynamic`                              | [`max_threads auto`](performance.md#max_threads)                              |
| Filtrado de solicitudes del servidor web    | Rutas y matchers de Caddy                                                     |

## Filtrado de solicitudes HTTP

Al migrar desde un paquete estándar de Nginx o Apache, revisa cualquier filtrado de solicitudes que hiciera el servidor web antes de que PHP-FPM recibiera la solicitud.
FrankenPHP está construido sobre Caddy, por lo que los métodos y encabezados HTTP válidos pasan por el enrutamiento normal de Caddy, salvo que tu `Caddyfile` u otro proxy los rechace antes.

Por ejemplo, algunos servidores web rechazan las solicitudes `TRACE` por defecto.
Si tu aplicación debe conservar ese comportamiento, agrega un matcher explícito antes de `php_server`:

```caddyfile
example.com {
    @trace method TRACE
    respond @trace 405

    root /var/www/app/public
    php_server
}
```

Aplica el mismo enfoque a cualquier política más estricta de métodos o encabezados que aplicara tu servidor web anterior.
Lo mismo ocurre con los nombres de los encabezados de solicitud: algunos servidores web o proxies rechazan o descartan nombres de campos HTTP válidos pero poco comunes antes de que PHP-FPM los vea, mientras que FrankenPHP puede pasarlos a la aplicación PHP.

## Paso 1: reemplazar la configuración de tu servidor web

Una configuración típica de Nginx + PHP-FPM:

```nginx
# /etc/nginx/sites-available/example.com
server {
    listen 80;
    server_name example.com;
    root /var/www/app/public;
    index index.php;

    location / {
        try_files $uri $uri/ /index.php$is_args$args;
    }

    location ~ \.php$ {
        fastcgi_pass unix:/run/php/php-fpm.sock;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        include fastcgi_params;
    }
}
```

Se convierte en un único `Caddyfile`:

```caddyfile
example.com {
    root /var/www/app/public
    php_server
}
```

Eso es todo. La directiva `php_server` se encarga del enrutamiento de PHP, de un comportamiento similar a `try_files` y de servir los archivos estáticos.

## Paso 2: migrar la configuración de PHP

Tu `php.ini` existente funciona tal cual. Consulta [Configuración](config.md) para saber dónde colocarlo según tu método de instalación.

Una opción cambia de significado: `max_execution_time` cuenta el tiempo real transcurrido en FrankenPHP, mientras que las compilaciones no ZTS de PHP-FPM en Linux cuentan el tiempo de CPU.
Esperar una consulta a la base de datos, una llamada HTTP, `sleep()` o el bloqueo de un archivo de sesión ahora cuenta para el límite, por lo que un valor ajustado para PHP-FPM puede ser demasiado bajo.

También puedes establecer directivas directamente en el `Caddyfile`:

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M
        php_ini max_execution_time 30
    }
}

example.com {
    root /var/www/app/public
    php_server
}
```

## Paso 3: ajustar el tamaño del pool

En PHP-FPM, ajustas `pm.max_children` para controlar el número de procesos worker.
En FrankenPHP, el equivalente es `num_threads`:

```caddyfile
{
    frankenphp {
        num_threads 16
    }
}
```

Por defecto, FrankenPHP inicia 2 hilos por CPU. Para un escalado dinámico similar a `pm = dynamic` de PHP-FPM:

```caddyfile
{
    frankenphp {
        num_threads 4
        max_threads auto
    }
}
```

## Paso 4: migración de Docker

Una configuración Docker típica de PHP-FPM con dos contenedores (Nginx + PHP-FPM) puede reemplazarse por un único contenedor:

**Antes:**

```yaml
# compose.yaml
services:
  nginx:
    image: nginx:1
    volumes:
      # montar la configuración de Nginx en el contenedor
      - ./config:/etc/nginx/conf.d
      - .:/var/www/app
    ports:
      - "80:80"
      - "443:443"

  php:
    image: php:8.5-fpm
    volumes:
      - .:/var/www/app
```

**Después:**

```yaml
# compose.yaml
services:
  php:
    image: dunglas/frankenphp:1-php8.5
    volumes:
      - .:/var/www/app
      # montar el Caddyfile en el contenedor
      - ./config:/etc/frankenphp
      - caddy_data:/data
      - caddy_config:/config
    ports:
      - "80:80"
      - "443:443"
      - "443:443/udp"

volumes:
  caddy_data:
  caddy_config:
```

Si necesitas extensiones PHP adicionales, consulta [Construir una imagen Docker personalizada](docker.md#cómo-instalar-más-extensiones-de-php).

Para configuraciones Docker específicas de frameworks, consulta [Symfony Docker](https://github.com/dunglas/symfony-docker) y [ejecutar Laravel con la imagen Docker de FrankenPHP](laravel.md#ejecutar-laravel-con-la-imagen-docker-de-frankenphp).

## Paso 5: considerar el modo worker (opcional)

En [modo clásico](classic.md), FrankenPHP funciona como PHP-FPM: cada solicitud inicia la aplicación desde cero. Es un punto de partida seguro para la migración.

Para un mejor rendimiento, puedes cambiar al [modo worker](worker.md), que inicia tu aplicación una sola vez y la mantiene en memoria:

```caddyfile
example.com {
    root /var/www/app/public
    php_server {
        root /var/www/app/public
        worker index.php 4
    }
}
```

> [!CAUTION]
>
> El modo worker mantiene tu aplicación en memoria entre solicitudes. Asegúrate de que tu código no dependa de que el estado global se reinicie entre solicitudes. Frameworks como [Symfony](worker.md#modo-worker-para-symfony), [Laravel](laravel.md#laravel-octane) y [API Platform](https://api-platform.com) soportan este modo de forma nativa.

## Qué puedes eliminar

Después de migrar, ya no necesitas:

- Nginx o Apache
- PHP-FPM (servicio/proceso `php-fpm`)
- La configuración de FastCGI
- Certificados TLS autogestionados (Caddy se encarga de ellos automáticamente)
