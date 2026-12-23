---
title: "Modelo de seguridad de FrankenPHP: límites de confianza entre Go y PHP"
description: "Dónde se sitúa el límite de confianza de FrankenPHP: qué entradas no son confiables, de qué es responsable el runtime Go/C y qué corresponde a la aplicación PHP o a los proyectos upstream."
---

# Modelo de seguridad

Este documento describe el modelo de confianza de FrankenPHP: qué entradas son confiables, cuáles no, y dónde se sitúa el límite entre ellas.
Su objetivo es ayudar a las auditorías de seguridad y a los escáneres automatizados a razonar sobre **el propio FrankenPHP**, no sobre las aplicaciones PHP que sirve.

Para los mecanismos internos mencionados aquí (hilos, la frontera CGO, el aislamiento del entorno), consulta [Funcionamiento interno](internals.md).
Para la persistencia del estado en procesos de larga duración, consulta [Modo worker](worker.md).

## Límites de confianza

FrankenPHP se ejecuta en una pila con cuatro actores distintos:

| Actor                             | Confianza                      | Notas |
| --------------------------------- | ------------------------------ | ----- |
| **Cliente remoto**                | No confiable                   | La solicitud HTTP (método, URI, encabezados, cookies, cuerpo, archivos subidos) es la fuente principal de entrada contaminada. |
| **Operador**                      | Confiable                      | Proporciona la configuración del despliegue: el `Caddyfile`, las variables de entorno, `php.ini`, las extensiones PHP y los módulos de Caddy instalados, y el propio código de la aplicación. |
| **Código de la aplicación PHP**   | Confiable *por su procedencia* | Desplegado por el operador, por lo que FrankenPHP nunca ejecuta código proporcionado por un atacante, pero este código *consume* datos de solicitud no confiables. |
| **FrankenPHP (Go + C)**           | Base de computación confiable  | Integra PHP, transporta los datos de entrada y salida, y aísla las solicitudes y los hilos. Sus propios defectos son lo que abarca este documento. |

## Procedencia del código frente a contaminación de los datos

Esta es la distinción más importante, y la que resuelve la mayor parte de la confusión sobre "¿confiamos en PHP o no?":

- **La procedencia del código es confiable.** FrankenPHP solo ejecuta archivos PHP desplegados por el operador: el script resuelto bajo la raíz de documentos, o el script de worker configurado. Nunca evalúa código transportado en la propia solicitud (cuerpo, cadena de consulta, encabezados): la frontera de la SAPI transporta *datos*, nunca *código* no confiable.
- **Los datos de la solicitud están contaminados.** Todo lo que el código PHP lee de la solicitud (`$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER`, `php://input`) no es confiable, exactamente igual que en cualquier SAPI de PHP. Sanearlo es tarea de la aplicación.

Así, "confiamos en lo que viene de PHP" es cierto para el *código*, mientras que "la SAPI transporta entrada no confiable" es cierto para los *datos*: ambas afirmaciones no se contradicen.
La tarea de FrankenPHP es transportar fielmente esos datos contaminados y evitar que los datos de una solicitud se filtren a otra.

## De qué es responsable FrankenPHP

La base de computación confiable tiene tres tareas. Los defectos de seguridad de FrankenPHP se encuentran en una de ellas:

1. **Transporte fiel**: trasladar la solicitud a las superglobales de PHP y a `php://input`, y devolver al cliente la salida y los encabezados de PHP, sin introducir inyecciones (inyección de encabezados/CRLF, request smuggling, ejecución del archivo equivocado).
2. **Aislamiento**: evitar que el estado propio de una solicitud pase de una solicitud a otra, de un hilo PHP a otro o de una iteración de worker a otra.
3. **Seguridad de memoria**: gestionar la frontera CGO (Go ↔ C/PHP) sin corromper la memoria.

## Dentro del alcance: la superficie de ataque propia de FrankenPHP

Estas son las superficies que pertenecen a FrankenPHP. Una vulnerabilidad aquí es una vulnerabilidad de FrankenPHP:

- **Traslado de la solicitud a las superglobales** (`cgi.go`, `frankenphp_register_server_vars`): construcción de `$_SERVER`, `REMOTE_ADDR`, `SCRIPT_NAME`, `PATH_INFO` y las demás variables CGI a partir de la solicitud.
- **Resolución de la ruta del script PHP**: la ruta de la solicitud se divide según `split_path` (`.php` por defecto) en `SCRIPT_NAME` / `PATH_INFO`, y luego se une a la raíz de documentos con `sanitizedPathJoin` (`filepath.Join(root, filepath.Clean("/"+reqPath))`), lo que impide que `SCRIPT_FILENAME` salga de la raíz de documentos (path traversal). La directiva `php_server` establece además una reescritura `try_files` predeterminada que dirige las solicitudes a archivos existentes o al controlador frontal, lo que mitiga el error clásico de PHP-FPM de ejecutar el archivo equivocado.
- **Aislamiento del estado en modo worker**: FrankenPHP reinicia `$_GET`, `$_POST`, `$_COOKIE`, `$_FILES`, `$_SERVER` y `$_REQUEST` entre solicitudes, borra explícitamente `$_SESSION` (que de otro modo se filtraría entre solicitudes) y las variables añadidas por `output_add_rewrite_var()`, y libera los objetos que una solicitud dejó en las superglobales antes de que comience la siguiente, pero **`$_ENV` no se reinicia**, y las escrituras de `putenv()`, las retrollamadas de `register_shutdown_function()` (ejecutadas cuando el script de worker se detiene, en la solicitud que lo detiene), el estado del último error de PHP y sus extensiones (`error_get_last()`, `libxml_get_errors()`, ...), el estado de otras funciones no relacionadas con la solicitud (`strtok()`, `http_get_last_response_headers()`, ...), las variables `static`, las propiedades estáticas de clase, las variables globales y la configuración del motor en tiempo de ejecución (`ini_set()`, el contexto de flujo predeterminado, la zona horaria predeterminada, el directorio de trabajo, ...) persisten entre las solicitudes del mismo hilo. Los datos específicos de una solicitud o de un usuario que queden en ese estado pueden filtrarse a una solicitud posterior (consulta [Modo worker](worker.md#persistencia-del-estado)).
- **Aislamiento del entorno por hilo**: `frankenphp_putenv()` / `frankenphp_getenv()` operan sobre un `sandboxed_env` local al hilo. Las escrituras de `putenv()` permanecen dentro de ese entorno aislado y nunca llegan al entorno global del proceso del sistema operativo, por lo que un secreto establecido por una solicitud no puede filtrarse a los procesos hijos (`proc_open`, `exec`, ...), al lado Go/Caddy ni a otros hilos. En modo worker, sigue siendo visible para las solicitudes siguientes del mismo hilo hasta que el script de worker se reinicia. A un proceso hijo que deba ver una variable de este tipo hay que pasársela explícitamente, mediante el argumento de entorno de `proc_open()` (consulta [Funcionamiento interno](internals.md#aislamiento-del-entorno-por-hilo)).
- **Frontera de memoria CGO**: fijación (pinning) de cadenas de Go y ciclos de vida de `C.CString()` / `free()` a través de la frontera Go ↔ C.
- **API de administración de Caddy**: los endpoints `/frankenphp/workers/restart` y `/frankenphp/threads`, expuestos a través de la API de administración de Caddy (que escucha en `localhost:2019` por defecto). Exponer ese endpoint más allá de localhost es decisión del operador.
- **Gestión de proxies de confianza**: los encabezados `X-Forwarded-*` entrantes siempre llegan a PHP como valores contaminados `$_SERVER['HTTP_X_FORWARDED_*']`; solo se confía en ellos para derivar la IP real del cliente y el esquema cuando [`trusted_proxies`](production.md#ejecutar-detrás-de-un-proxy-inverso) está configurado.
- **Cuerpos de solicitud lentos**: un cliente que anuncia un cuerpo y luego lo envía a cuentagotas o lo detiene retiene el hilo que lo maneja durante todo ese tiempo. Con un pool de hilos limitado, suficientes conexiones de este tipo lo agotan (DoS por slow-POST). FrankenPHP aplica por defecto un tiempo límite de inactividad de 60 s a la lectura del cuerpo ([`request_body_timeout`](config.md#configuración-de-caddyfile)), y restablece el plazo antes de cada lectura, de modo que una subida constante de cualquier tamaño se completa, mientras que una detenida se corta con una respuesta `408 Request Timeout` y se libera el hilo. Un script que lee el cuerpo por sí mismo, mediante `php://input` o `request_parse_body()`, recibe una `FrankenPHP\RequestBodyIncompleteException` en lugar de un cuerpo truncado.

## Fuera del alcance

- **Vulnerabilidades en el código PHP de la aplicación** (inyección SQL, XSS, deserialización insegura, etc.). FrankenPHP entrega a la aplicación los datos no confiables de la solicitud sin modificarlos; defenderse de ellos es responsabilidad de la aplicación, igual que con cualquier SAPI.
- **Fallos en los componentes upstream** que usa FrankenPHP (PHP, Caddy, Go) o en los proyectos construidos sobre él (Laravel Octane, Symfony Runtime). Infórmalos al proyecto correspondiente.

## Informar de una vulnerabilidad

Consulta [`SECURITY.md`](../../SECURITY.md) para saber cómo informar de un problema de seguridad que afecte a FrankenPHP.
