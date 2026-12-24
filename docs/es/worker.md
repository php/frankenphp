---
title: "Modo worker de FrankenPHP: mantén tu aplicación PHP en memoria"
description: Ejecuta FrankenPHP en modo worker para mantener tu aplicación PHP iniciada entre peticiones, reducir el coste de arranque y servir respuestas en milisegundos.
---

# Usando los workers de FrankenPHP

Inicia tu aplicación una vez y manténla en memoria.
FrankenPHP gestionará las peticiones entrantes en unos pocos milisegundos.

## Iniciando scripts de worker de FrankenPHP

### Ejecutar un worker de FrankenPHP con Docker

Establece el valor de la variable de entorno `FRANKENPHP_CONFIG` a `worker /path/to/your/worker/script.php`:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker /app/path/to/your/worker/script.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Ejecutar un worker de FrankenPHP con el binario autónomo

Usa la opción `--worker` del comando `php-server` para servir el contenido del directorio actual usando un worker:

```bash
frankenphp php-server --worker /path/to/your/worker/script.php
```

Si tu aplicación PHP está [incrustada en el binario](embed.md), puedes agregar un `Caddyfile` personalizado en el directorio raíz de la aplicación.
Será usado automáticamente.

También es posible [reiniciar el worker al detectar cambios en archivos](config.md#observando-cambios-en-archivos) con la opción `--watch`.
El siguiente comando activará un reinicio si algún archivo que termine en `.php` en el directorio `/path/to/your/app/` o sus subdirectorios es modificado:

```bash
frankenphp php-server --worker /path/to/your/worker/script.php --watch="/path/to/your/app/**/*.php"
```

Esta función se utiliza frecuentemente en combinación con [hot reloading](hot-reload.md).

## Modo worker para Symfony

Consulta [la documentación del modo worker de Symfony con FrankenPHP](symfony.md#modo-worker-de-symfony-con-frankenphp).

## Modo worker para Laravel Octane

Consulta [la documentación de Laravel Octane con FrankenPHP](laravel.md#laravel-octane).

## Escribir un script de worker personalizado para FrankenPHP

El siguiente ejemplo muestra cómo crear tu propio script de worker sin depender de una biblioteca de terceros:

```php
<?php
// public/index.php

// Iniciar tu aplicación
require __DIR__.'/vendor/autoload.php';

$myApp = new \App\Kernel();
$myApp->boot();

// Manejador fuera del bucle para mejor rendimiento (menos trabajo)
$handler = static function () use ($myApp) {
    try {
        // Llamado cuando se recibe una petición,
        // las superglobales, php://input y similares se reinician
        echo $myApp->handle($_GET, $_POST, $_COOKIE, $_FILES, $_SERVER);
    } catch (\Throwable $exception) {
        // `set_exception_handler` se llama solo cuando el script de worker termina,
        // lo cual puede no ser lo que esperas, así que captura y maneja excepciones aquí
        (new \MyCustomExceptionHandler)->handleException($exception);
    }
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);

    // Haz algo después de enviar la respuesta HTTP
    $myApp->terminate();

    // Llama al recolector de basura para reducir las posibilidades de que se active en medio de la generación de una página
    gc_collect_cycles();

    if (!$keepRunning) break;
}

// Limpieza
$myApp->shutdown();
```

Luego, inicia tu aplicación y usa la variable de entorno `FRANKENPHP_CONFIG` para configurar tu worker:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Por omisión, se inician 2 workers por CPU.
También puedes configurar el número de workers a iniciar:

```bash
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php 42" \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

### Usar PSR-15

Si tu aplicación utiliza [PSR-15](https://www.php-fig.org/psr/psr-15/) en lugar de superglobales, convierte la petición y la respuesta en los extremos del manejador con [`nyholm/psr7`](https://github.com/Nyholm/psr7) y [`nyholm/psr7-server`](https://github.com/Nyholm/psr7-server):

```console
composer require nyholm/psr7 nyholm/psr7-server psr/http-server-handler
```

```php
<?php
// public/index.php

require __DIR__.'/vendor/autoload.php';

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7Server\ServerRequestCreator;

$myApp = new \App\Kernel(); // implementa Psr\Http\Server\RequestHandlerInterface
$myApp->boot();

$psr17Factory = new Psr17Factory();
$creator = new ServerRequestCreator(
    $psr17Factory, // ServerRequestFactory
    $psr17Factory, // UriFactory
    $psr17Factory, // UploadedFileFactory
    $psr17Factory, // StreamFactory
);

$handler = static function () use ($myApp, $creator) {
    $response = $myApp->handle($creator->fromGlobals());

    http_response_code($response->getStatusCode());
    foreach ($response->getHeaders() as $name => $values) {
        foreach ($values as $value) {
            header("$name: $value", false);
        }
    }
    echo $response->getBody();
};

$maxRequests = (int)($_SERVER['MAX_REQUESTS'] ?? 0);
for ($nbRequests = 0; !$maxRequests || $nbRequests < $maxRequests; ++$nbRequests) {
    $keepRunning = \frankenphp_handle_request($handler);
    gc_collect_cycles();
    if (!$keepRunning) break;
}
```

### Reiniciar el worker después de un número determinado de peticiones

Como PHP no fue diseñado originalmente para procesos de larga duración, aún hay muchas bibliotecas y códigos heredados que generan fugas de memoria.
Una solución para usar este tipo de código en modo worker es reiniciar el script de worker después de procesar un cierto número de peticiones:

El fragmento de worker anterior permite configurar un número máximo de peticiones a manejar estableciendo una variable de entorno llamada `MAX_REQUESTS`.

### Reiniciar workers manualmente

Aunque es posible reiniciar workers [al detectar cambios en archivos](config.md#observando-cambios-en-archivos), también es posible reiniciar todos los workers
de manera controlada a través de la [API de administración de Caddy](https://caddyserver.com/docs/api). Si el admin está habilitado en tu
[Caddyfile](config.md#configuración-de-caddyfile), puedes activar el endpoint de reinicio con una simple petición POST como esta:

```bash
curl -X POST http://localhost:2019/frankenphp/workers/restart
```

### Fallos en workers

Si un script de worker falla con un código de salida distinto de cero, FrankenPHP lo reiniciará con una estrategia de retroceso exponencial.
Si el script de worker permanece activo más tiempo que el último retroceso × 2,
no penalizará al script de worker y lo reiniciará nuevamente.
Sin embargo, si el script de worker continúa fallando con un código de salida distinto de cero en un corto período de tiempo
(por ejemplo, tener un error tipográfico en un script), FrankenPHP fallará con el error: `too many consecutive failures`.

El número de fallos consecutivos puede configurarse en tu [Caddyfile](config.md#configuración-de-caddyfile) con la opción `max_consecutive_failures`:

```caddyfile
frankenphp {
    worker {
        # ...
        max_consecutive_failures 10
    }
}
```

### Número de hilos

Los hilos de los workers se suman a `num_threads`, que cuenta los hilos reservados para las peticiones que ningún worker atiende, y `max_threads` limita el proceso completo, workers incluidos.

Cuando no se establece, `num_threads` toma por omisión lo que queda de 2x el número de CPUs disponibles una vez que los workers tienen sus hilos, y uno como mínimo: un worker con el `num` predeterminado deja un hilo para las demás peticiones.

## Comportamiento de las superglobales

Las [superglobales de PHP](https://www.php.net/manual/language.variables.superglobals.php) (`$_SERVER`, `$_ENV`, `$_GET`...)
se comportan de la siguiente manera:

- antes de la primera llamada a `frankenphp_handle_request()`, las superglobales contienen valores vinculados al script de worker en sí
- durante y después de la llamada a `frankenphp_handle_request()`, las superglobales contienen valores generados a partir de la petición HTTP procesada; cada llamada a `frankenphp_handle_request()` cambia los valores de las superglobales

Para acceder a las superglobales del script de worker dentro de la retrollamada, debes copiarlas e importar la copia en el ámbito de la retrollamada:

```php
<?php
// Copia la superglobal $_SERVER del worker antes de la primera llamada a frankenphp_handle_request()
$workerServer = $_SERVER;

$handler = static function () use ($workerServer) {
    var_dump($_SERVER); // $_SERVER vinculado a la petición
    var_dump($workerServer); // $_SERVER del script de worker
};

// ...
```

La mayoría de las superglobales (`$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER`, `$_REQUEST`) se reinician automáticamente entre peticiones.
Sin embargo, **`$_ENV` actualmente no se reinicia entre peticiones**.
Esto significa que cualquier modificación realizada en `$_ENV` durante una petición persistirá y será visible para las peticiones posteriores gestionadas por el mismo hilo de worker.
Evita almacenar datos sensibles o específicos de una petición en `$_ENV`.

## Persistencia del estado

Como el modo worker mantiene vivo el proceso PHP entre peticiones, FrankenPHP solo reinicia el estado vinculado a la petición HTTP que se está gestionando: las superglobales (excepto `$_ENV`), el cuerpo de la petición, los encabezados y la salida de la respuesta, y la sesión.
Todo lo demás se comparte entre las peticiones gestionadas por el mismo hilo, como en un script CLI de larga duración, incluyendo:

- **Variables estáticas**: Las variables declaradas con `static` dentro de funciones o métodos conservan sus valores entre peticiones.
- **Propiedades estáticas de clase**: Las propiedades estáticas de las clases persisten entre peticiones.
- **Variables globales**: Las variables en el ámbito global del script de worker persisten entre peticiones.
- **Cachés en memoria**: Cualquier dato almacenado en memoria (arrays, objetos) fuera del manejador de peticiones persiste.
- **Configuración del motor en tiempo de ejecución**: Los cambios realizados con `ini_set()`, `stream_context_set_default()`, `date_default_timezone_set()`, `chdir()`, `stream_wrapper_register()`, `set_error_handler()` o `set_exception_handler()` siguen vigentes para las peticiones posteriores. Nunca almacenes ahí valores específicos de una petición o de un usuario, como credenciales en el contexto de flujo predeterminado: en su lugar, pasa un contexto explícito a cada llamada. Esto incluye `set_time_limit()`, que cambia `max_execution_time`: después de que una petición llama a `set_time_limit(0)`, las peticiones posteriores en su hilo no tienen límite de tiempo.
- **Estado del motor y de las extensiones**: `error_get_last()`, `libxml_get_errors()` y `libxml_get_last_error()` devuelven los errores que dejó una petición anterior. `http_get_last_response_headers()` devuelve los encabezados de respuesta de la última llamada HTTP realizada en el hilo, incluso por una petición anterior. `strtok()` continúa con la cadena que le pasó una petición anterior. `mt_rand()`, `rand()`, `shuffle()`, `str_shuffle()` y `array_rand()` comparten un mismo generador, inicializado con una semilla en su primer uso o mediante `mt_srand()` o `srand()`, y que no recibe una nueva semilla entre peticiones: las peticiones posteriores continúan su secuencia. `lcg_value()` también usa un generador cuya semilla se establece una vez por hilo y que el código PHP no puede volver a inicializar. Los errores, encabezados y cadenas pueden contener datos de otro cliente, y los valores aleatorios que ve un cliente pueden permitirle predecir los que se generen más tarde para otros clientes en el mismo hilo: reinícialos como se muestra a continuación.
- **Objetos en ciclos de referencias**: El recolector de basura los destruye cuando PHP lo activa, posiblemente mientras se gestiona una petición posterior, por lo que sus destructores se ejecutan en esa petición y su salida llega al cliente de esta. Llama a `gc_collect_cycles()` después de que `frankenphp_handle_request()` retorne, como en el ejemplo anterior.
- **Funciones de cierre**: Las retrollamadas registradas con `register_shutdown_function()` se ejecutan cuando el script de worker se detiene, no al final de la petición que las registró, y permanecen en memoria hasta entonces. Si una petición detiene el script (`exit()`, un error fatal, un tiempo de espera agotado), se ejecutan dentro de esa petición, y su salida y encabezados llegan al cliente de esta. Regístralas una sola vez, fuera del manejador, y ejecuta el trabajo propio de cada petición al final del manejador o después de que `frankenphp_handle_request()` retorne.
- **Configuración de todo el proceso**: `umask()` y `setlocale()` modifican todo el proceso de FrankenPHP, no solo el hilo actual. El modo worker no los restaura entre peticiones, y en todos los modos también afectan a las peticiones que se ejecutan al mismo tiempo. Establécelos una sola vez al inicio, o llama a `chmod()` sobre los archivos creados en lugar de cambiar la umask.

Esto es así por diseño y es lo que hace que el modo worker sea rápido. Sin embargo, requiere atención para evitar efectos secundarios no deseados:

```php
<?php
function getCounter(): int {
    static $count = 0;
    return ++$count; // ¡Se incrementa entre peticiones!
}

$handler = static function () {
    echo getCounter(); // 1, 2, 3, ... para cada petición en este hilo
};

while (\frankenphp_handle_request($handler)) {
    // ...
}
```

Al escribir scripts de worker, asegúrate de reiniciar cualquier estado específico de la petición entre peticiones.
PHP proporciona funciones para reiniciar el estado del motor y de las extensiones enumerado anteriormente:

```php
<?php
$handler = static function () {
    // ...
};
$timeLimit = (int) ini_get('max_execution_time');

while (\frankenphp_handle_request($handler)) {
    set_time_limit($timeLimit);
    error_clear_last();
    libxml_clear_errors(); // requiere la extensión libxml
    http_clear_last_response_headers(); // PHP 8.4+
    mt_srand(); // nueva semilla aleatoria, como fuera del modo worker
}
```

Pasa la cadena que se va a dividir en tokens en la primera llamada a `strtok()` de cada petición, en lugar de depender de una llamada anterior.
Es preferible usar una instancia de `Random\Randomizer` con su propio motor en lugar de establecer la semilla del generador global.
Genera los valores sensibles para la seguridad, como tokens y contraseñas, con `random_int()`, `random_bytes()` o `Random\Randomizer` (su motor predeterminado es criptográficamente seguro), nunca con `mt_rand()`, `rand()` o `lcg_value()`.

Frameworks como [Symfony](symfony.md) y [Laravel Octane](laravel.md) se encargan de reiniciar la mayor parte del estado por ti, pero es posible que aún debas reiniciar tus propios servicios. Con Symfony, los servicios que contienen estado específico de una petición deben implementar [`Symfony\Contracts\Service\ResetInterface`](https://github.com/symfony/contracts/blob/main/Service/ResetInterface.php) para que el kernel los reinicie entre peticiones.
