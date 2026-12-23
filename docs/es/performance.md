---
title: Guía de optimización del rendimiento de FrankenPHP
description: "Optimiza FrankenPHP para lograr mayor rendimiento y menor latencia: número de hilos, modo worker, glibc frente a musl, runtime de Go, OPcache, JIT y opciones del Caddyfile."
---

# Rendimiento

Por defecto, FrankenPHP intenta ofrecer un buen compromiso entre rendimiento y facilidad de uso.
Sin embargo, es posible mejorar sustancialmente el rendimiento usando una configuración adecuada.

## Ajustar los hilos y workers de FrankenPHP

Por defecto, FrankenPHP inicia 2 veces más hilos y workers (en modo worker) que el número de CPUs disponibles.

Los valores apropiados dependen en gran medida de cómo está escrita tu aplicación, qué hace y tu hardware.
Recomendamos encarecidamente cambiar estos valores. Para una mejor estabilidad del sistema, se recomienda que `max_threads` x `memory_limit` < `available_memory`, ya que `max_threads` acota todos los hilos que ejecuta el proceso.

Para encontrar los valores correctos, es mejor ejecutar pruebas de carga que simulen tráfico real.
[k6](https://k6.io) y [Gatling](https://gatling.io) son buenas herramientas para esto.

Para configurar el número de hilos, usa la opción `num_threads` de la directiva global `frankenphp`.

Para cambiar el número de workers, usa la opción `num` de la sección `worker` de la directiva `frankenphp`.

`num_threads` cuenta los hilos que atienden las solicitudes que ningún worker atiende, y los hilos que inicia un worker se suman a ellos, por lo que asignar más hilos a un worker nunca resta capacidad al resto del sitio. `max_threads` limita el proceso completo, workers incluidos, que es lo que acota la heurística de memoria de `auto`. El log de inicio informa del total resultante, como `total_threads` y `worker_threads`.

### `max_threads`

Aunque siempre es mejor saber exactamente cómo será tu tráfico, las aplicaciones reales tienden a ser más impredecibles.
La [configuración `max_threads`](config.md#configuración-de-caddyfile) permite a FrankenPHP generar automáticamente hilos adicionales en tiempo de ejecución hasta el límite especificado.
`max_threads` puede ayudarte a determinar cuántos hilos necesitas para manejar tu tráfico y puede hacer que el servidor sea más resiliente a picos de latencia.
Si se establece en `auto`, el límite se estimará dividiendo la memoria disponible entre el `memory_limit` de tu `php.ini`.
La memoria disponible es la del sistema, limitada por el límite de memoria del runtime de Go: `frankenphp run` y `frankenphp php-server`
lo establecen en el 90% del límite de memoria del contenedor, o de la memoria del sistema si no hay ninguno (`AUTOMEMLIMIT` cambia esta proporción),
y `GOMEMLIMIT` lo establece explícitamente. Si no puede hacerlo, por ejemplo fuera de Linux sin `GOMEMLIMIT`,
`auto` tomará por defecto el doble de los hilos iniciados en el arranque. Ten en cuenta que `auto` puede subestimar fuertemente el número de hilos necesarios.
`max_threads` es similar a [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children) de PHP FPM. La principal diferencia es que FrankenPHP usa hilos en lugar de procesos y los delega automáticamente entre diferentes scripts de worker y el 'modo clásico' según sea necesario.

## Modo worker para un mayor rendimiento

Habilitar [el modo worker de FrankenPHP](worker.md) mejora drásticamente el rendimiento,
pero tu aplicación debe adaptarse para ser compatible con este modo:
debes crear un script de worker y asegurarte de que la aplicación no tenga fugas de memoria.

## Evitar musl en producción: preferir compilaciones con glibc

La variante Alpine Linux de las imágenes Docker oficiales y los binarios predeterminados que proporcionamos usan [la libc musl](https://musl.libc.org).

Se sabe que PHP es [más lento](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381) cuando usa esta biblioteca C alternativa en lugar de la biblioteca GNU tradicional,
especialmente cuando se compila en modo ZTS (thread-safe), que es requerido para FrankenPHP. La diferencia puede ser significativa en un entorno con muchos hilos.

Además, [algunos errores solo ocurren cuando se usa musl](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl).

En entornos de producción, recomendamos usar FrankenPHP vinculado a glibc, compilado con un nivel de optimización adecuado.

Esto se puede lograr usando las imágenes Docker de Debian, usando [los paquetes .deb, .rpm o .apk de nuestros mantenedores](https://pkgs.henderkes.com), o [compilando FrankenPHP desde las fuentes](compile.md).

Para contenedores más ligeros o más seguros, puedes considerar [una imagen Debian endurecida](docker.md#endurecimiento-de-imágenes) en lugar de Alpine.

## Configuración del runtime de Go para FrankenPHP

FrankenPHP está escrito en Go.

En general, el runtime de Go no requiere ninguna configuración especial, pero en ciertas circunstancias,
una configuración específica mejora el rendimiento.

Probablemente quieras establecer la variable de entorno `GODEBUG` en `cgocheck=0` (el valor predeterminado en las imágenes Docker de FrankenPHP).

Si ejecutas FrankenPHP en contenedores (Docker, Kubernetes, LXC...) y limitas la memoria disponible para los contenedores,
establece la variable de entorno `GOMEMLIMIT` en la cantidad de memoria disponible.

Para más detalles, [lee la referencia de las variables de entorno del runtime de Go](https://pkg.go.dev/runtime#hdr-Environment_Variables) para aprovechar al máximo el runtime.

## `file_server`

Por defecto, la directiva `php_server` configura automáticamente un servidor de archivos para
servir archivos estáticos (assets) almacenados en el directorio raíz.

Esta característica es conveniente, pero tiene un costo.
Para deshabilitarla, usa la siguiente configuración:

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

Además de los archivos estáticos y los archivos PHP, `php_server` también intentará servir los archivos de índice de tu aplicación
y los índices de directorio (`/path/` -> `/path/index.php`). Si no necesitas índices de directorio,
puedes deshabilitarlos definiendo explícitamente `try_files` de esta manera:

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # agregar explícitamente la raíz aquí permite un mejor almacenamiento en caché
}
```

Esto puede reducir significativamente el número de operaciones de archivo innecesarias (alrededor de un 6% menos de tiempo de CPU por solicitud para una aplicación Symfony en modo worker).
Un equivalente con worker de la configuración anterior sería:

```caddyfile
route {
    php_server { # usa "php" en lugar de "php_server" si no necesitas en absoluto el servidor de archivos
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # enviar todas las solicitudes directamente al worker
        }
    }
}
```

Un enfoque alternativo con 0 operaciones innecesarias de sistema de archivos sería usar en su lugar la directiva `php` y separar
los archivos de PHP por ruta. Este enfoque funciona bien si toda tu aplicación es servida por un solo archivo de entrada.
Un ejemplo de [configuración](config.md#configuración-de-caddyfile) que sirve archivos estáticos detrás de una carpeta `/assets` podría verse así:

```caddyfile
# Caddyfile: separar los assets estáticos de las solicitudes PHP para evitar búsquedas en el sistema de archivos
route {
    @assets {
        path /assets/*
    }

    # todo lo que está detrás de /assets es manejado por el servidor de archivos
    file_server @assets {
        root /root/to/your/app
    }

    # todo lo que no está en /assets es manejado por tu archivo index o worker PHP
    rewrite index.php
    php {
        root /root/to/your/app # agregar explícitamente la raíz aquí permite un mejor almacenamiento en caché
    }
}
```

## Evitar los marcadores de posición (placeholders) del Caddyfile en rutas críticas

Puedes usar [marcadores de posición](https://caddyserver.com/docs/conventions#placeholders) en las directivas `root` y `env`.
Sin embargo, esto evita el almacenamiento en caché de estos valores y conlleva un costo significativo de rendimiento.

Si es posible, evita los marcadores de posición en estas directivas.

## `resolve_root_symlink`

Por defecto, si la raíz del documento es un enlace simbólico, se resuelve automáticamente por FrankenPHP (esto es necesario para que PHP funcione correctamente).
Si la raíz del documento no es un enlace simbólico, puedes deshabilitar esta característica.

```caddyfile
php_server {
    resolve_root_symlink false
}
```

Esto mejorará el rendimiento si la directiva `root` contiene [marcadores de posición](https://caddyserver.com/docs/conventions#placeholders).
La ganancia será negligible en otros casos.

## Rendimiento del registro (logs) de FrankenPHP

El registro es obviamente muy útil, pero, por definición,
requiere operaciones de E/S y asignaciones de memoria, lo que reduce considerablemente el rendimiento.
Asegúrate de [establecer el nivel de registro](https://caddyserver.com/docs/caddyfile/options#log) correctamente,
y registra solo lo necesario.

## Ajuste del rendimiento de PHP para FrankenPHP

FrankenPHP usa el intérprete oficial de PHP.
Todas las optimizaciones de rendimiento habituales relacionadas con PHP se aplican con FrankenPHP.

En particular:

- verifica que [OPcache](https://www.php.net/manual/book.opcache.php) esté instalado, habilitado y correctamente configurado
- habilita [optimizaciones del autoload de Composer](https://getcomposer.org/doc/articles/autoloader-optimization.md)
- asegúrate de que la caché `realpath` sea lo suficientemente grande para las necesidades de tu aplicación
- usa [preloading](https://www.php.net/manual/opcache.preloading.php)

Para más detalles, lee [la documentación de Symfony sobre la optimización del rendimiento](https://symfony.com/doc/current/performance.html)
(la mayoría de los consejos son útiles incluso si no usas Symfony).

### OPcache

Los límites predeterminados de OPcache están pensados para aplicaciones pequeñas.
Para una aplicación basada en un framework en producción, auméntalos:

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.memory_consumption 256
			opcache.interned_strings_buffer 64
			opcache.max_accelerated_files 32531
			opcache.validate_timestamps 0
		}
	}
}
```

Con `opcache.validate_timestamps` en `0`, PHP nunca comprueba si los scripts han cambiado:
reinicia el proceso de FrankenPHP después de cada despliegue, ya que recargar la configuración o reiniciar los workers conserva los scripts en caché.

### JIT

PHP incluye su [compilador JIT](https://www.php.net/manual/opcache.configuration.php#ini.opcache.jit) deshabilitado.
Habilitar el JIT de tipo tracing acelera la mayoría de las aplicaciones, especialmente en modo worker:

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.jit tracing
		}
	}
}
```

Medido en Linux con PHP 8.6, en tiempo de CPU por solicitud:

| Aplicación | Modo clásico | Modo worker          |
| ---------- | ------------ | -------------------- |
| Symfony    | -5%          | -10% a -15%          |
| Laravel    | -6%          | -7% a -13% (Octane)  |

El JIT almacena el código compilado en un búfer de 64 MB por defecto (`opcache.jit_buffer_size`).
Si `opcache_get_status()['jit']['buffer_free']` baja a `0`, el JIT deja de compilar código nuevo: aumenta el tamaño del búfer.

Si sufres caídas con el JIT, deshabilítalo con `opcache.jit disable` e [informa del error](https://github.com/php/php-src/issues).

## Usar nombres canónicos de encabezados HTTP

FrankenPHP almacena los encabezados de respuesta en la forma canónica de Go:
la primera letra y cada letra que sigue a un guion van en mayúscula, y las demás en minúscula (`Content-Type`, `X-Request-Id`).
Cuando un nombre de encabezado establecido con `header()`, o mediante un framework como con `$response->headers->set()` de Symfony, está en minúsculas,
Go asigna memoria para una copia canónica del mismo en cada respuesta.

```php
header('x-request-id: '.$id); // se copia a "X-Request-Id" en cada respuesta
header('X-Request-Id: '.$id); // se usa tal cual
```

Cada nombre en minúsculas cuesta unos 15 ns y una pequeña asignación de memoria por respuesta.
La ganancia es pequeña pero gratuita: los nombres de encabezados no distinguen entre mayúsculas y minúsculas, y Apache y NGINX con PHP-FPM manejan ambas grafías de la misma manera.

Conserva la grafía habitual de los nombres que contienen siglas, como `ETag` y `WWW-Authenticate`.

## Dividir el pool de hilos de FrankenPHP para endpoints lentos

Es común que las aplicaciones interactúen con servicios externos lentos, como una
API que tiende a ser poco confiable bajo alta carga o que consistentemente tarda 10+ segundos en responder.
En tales casos, puede ser beneficioso dividir el pool de hilos para tener pools "lentos" dedicados.
Esto evita que los endpoints lentos consuman todos los recursos/hilos del servidor y
limita la concurrencia de solicitudes hacia el endpoint lento, similar a un
pool de conexiones.

```caddyfile
# Caddyfile: pool de hilos de FrankenPHP dedicado a los endpoints lentos
example.com {
    php_server {
        root /app/public # la raíz de tu aplicación
        worker index.php {
            match /slow-endpoint/* # todas las solicitudes con la ruta /slow-endpoint/* son manejadas por este pool de hilos
            num 1 # mínimo 1 hilo para las solicitudes que coincidan con /slow-endpoint/*
            max_threads 20 # permitir hasta 20 hilos para las solicitudes que coincidan con /slow-endpoint/*, si es necesario
        }
        worker index.php {
            match * # todas las demás solicitudes son manejadas por separado
            num 1 # mínimo 1 hilo para las demás solicitudes, incluso si los endpoints lentos comienzan a colgarse
            max_threads 20 # permitir hasta 20 hilos para las demás solicitudes, si es necesario
        }
    }
}
```

En general, también es aconsejable manejar endpoints muy lentos de manera asíncrona, utilizando mecanismos relevantes como colas de mensajes.
