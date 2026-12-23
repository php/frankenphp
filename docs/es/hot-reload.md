---
title: Hot reload de FrankenPHP para PHP, plantillas y activos
description: Use el hot reload de FrankenPHP para actualizar código PHP, plantillas y activos frontend en el navegador sin recargar manualmente, con transformación opcional del DOM mediante Idiomorph.
---

# Hot reload

FrankenPHP incluye una función de **hot reload** integrada diseñada para mejorar significativamente la experiencia del desarrollador.

![Hot Reload](../hot-reload.png)

Esta función proporciona un flujo de trabajo similar a **Hot Module Replacement (HMR)** encontrado en herramientas modernas de JavaScript (como Vite o webpack).
En lugar de actualizar manualmente el navegador después de cada cambio de archivo (código PHP, plantillas, archivos JavaScript y CSS...),
FrankenPHP actualiza el contenido de la página en tiempo real.

El hot reload funciona de forma nativa con WordPress, Laravel, Symfony y cualquier otra aplicación o framework PHP.

Cuando está activada, FrankenPHP vigila el directorio de trabajo actual en busca de cambios en el sistema de archivos.
Cuando se modifica un archivo, envía una actualización [Mercure](mercure.md) al navegador.

Dependiendo de la configuración, el navegador:

- **Transformará el DOM** (preservando la posición de desplazamiento y el estado de los inputs) si [Idiomorph](https://github.com/bigskysoftware/idiomorph) está cargado.
- **Recargará la página** (recarga en vivo estándar) si Idiomorph no está presente.

## Habilitar el hot reload de FrankenPHP

Para habilitar el hot reload, active Mercure y luego agregue la subdirectiva `hot_reload` a la directiva `php_server` en su `Caddyfile`.

> [!WARNING]
> Esta función está destinada **únicamente a entornos de desarrollo**.
> No active `hot_reload` en producción, ya que esta función no es segura (expone detalles internos sensibles) y ralentiza la aplicación.

```caddyfile
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload
}
```

Por omisión, FrankenPHP vigilará todos los archivos en el directorio de trabajo actual que coincidan con este patrón glob: `./**/*.{css,env,gif,htm,html,jpg,jpeg,js,mjs,php,png,svg,twig,webp,xml,yaml,yml}`

Cuando el hot reload está habilitado, `opcache.revalidate_freq` toma por omisión el valor `0`, por lo que OPcache comprueba en cada solicitud si un script ha cambiado.
Establecerlo en un archivo `php.ini` o mediante la directiva `php_ini` tiene prioridad.

Es posible establecer explícitamente los archivos a vigilar usando la sintaxis glob:

```caddyfile
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload src/**/*{.php,.js} config/**/*.yaml
}
```

Use la forma larga de `hot_reload` para especificar el tema de Mercure a utilizar, así como qué directorios o archivos vigilar:

```caddyfile
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload {
        topic hot-reload-topic
        watch src/**/*.php
        watch assets/**/*.{ts,json}
        watch templates/
        watch public/css/
    }
}
```

## Integración del lado del cliente para el hot reload de FrankenPHP

Mientras el servidor detecta los cambios, el navegador necesita suscribirse a estos eventos para actualizar la página.
FrankenPHP expone la URL del Mercure Hub a utilizar para suscribirse a los cambios de archivos a través de la variable de entorno `$_SERVER['FRANKENPHP_HOT_RELOAD']`.

Una biblioteca JavaScript de conveniencia, [frankenphp-hot-reload](https://www.npmjs.com/package/frankenphp-hot-reload), también está disponible para manejar la lógica del lado del cliente.
Para usarla, agregue lo siguiente a su diseño principal:

```php
<!DOCTYPE html>
<title>FrankenPHP Hot Reload</title>
<?php if (isset($_SERVER['FRANKENPHP_HOT_RELOAD'])): ?>
<meta name="frankenphp-hot-reload:url" content="<?=$_SERVER['FRANKENPHP_HOT_RELOAD']?>">
<script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
<script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
<?php endif ?>
```

La biblioteca se suscribirá automáticamente al hub de Mercure, obtendrá la URL actual en segundo plano cuando se detecte un cambio en un archivo y transformará el DOM.
Está disponible como un paquete [npm](https://www.npmjs.com/package/frankenphp-hot-reload) y en [GitHub](https://github.com/dunglas/frankenphp-hot-reload).

Alternativamente, puede implementar su propia lógica del lado del cliente suscribiéndose directamente al hub de Mercure usando la clase nativa de JavaScript `EventSource`.

### Preservar nodos existentes del DOM

En casos poco frecuentes, como al usar herramientas de desarrollo [como la barra de depuración web de Symfony](https://github.com/symfony/symfony/pull/62970),
es posible que desee preservar nodos específicos del DOM.
Para hacerlo, agregue el atributo `data-frankenphp-hot-reload-preserve` al elemento HTML correspondiente:

```html
<div data-frankenphp-hot-reload-preserve><!-- Mi barra de depuración --></div>
```

## Hot reload con el modo worker de FrankenPHP

Si está ejecutando su aplicación en [modo worker](https://frankenphp.dev/docs/worker/), el script de su aplicación permanece en memoria.
Esto significa que los cambios en su código PHP no se reflejarán inmediatamente, incluso si el navegador se recarga.

Para la mejor experiencia de desarrollador, debe combinar `hot_reload` con [la subdirectiva `watch` en la directiva `worker`](config.md#observando-cambios-en-archivos).

- `hot_reload`: actualiza el **navegador** cuando los archivos cambian
- `worker.watch`: reinicia el worker cuando los archivos cambian

```caddyfile
# Caddyfile: combinar el hot reload de FrankenPHP con watch del worker para un flujo de desarrollo completo
localhost

mercure {
    anonymous
}

root public/
php_server {
    hot_reload
    worker {
        file /path/to/my_worker.php
        watch
    }
}
```

## Cómo funciona el hot reload de FrankenPHP

1. **Vigilancia**: FrankenPHP monitorea el sistema de archivos en busca de modificaciones usando [la biblioteca `e-dant/watcher`](https://github.com/e-dant/watcher) internamente (contribuimos con el binding de Go).
2. **Reinicio (modo worker)**: si `watch` está habilitado en la configuración del worker, el worker de PHP se reinicia para cargar el nuevo código.
3. **Envío**: se envía una carga útil JSON que contiene la lista de archivos modificados al [hub de Mercure](https://mercure.rocks) integrado.
4. **Recepción**: El navegador, escuchando a través de la biblioteca JavaScript, recibe el evento de Mercure.
5. **Actualización**:

- Si se detecta **Idiomorph**, obtiene el contenido actualizado y transforma el HTML actual para que coincida con el nuevo estado, aplicando los cambios al instante sin perder el estado.
- De lo contrario, se llama a `window.location.reload()` para recargar la página.
