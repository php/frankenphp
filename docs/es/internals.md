---
title: "Funcionamiento interno de FrankenPHP: hilos, máquina de estados y CGO"
description: "Cómo funciona FrankenPHP por dentro: pool de hilos PHP ZTS, máquina de estados en Go, frontera CGO con la SAPI de PHP, autoescalado y aislamiento del entorno por hilo."
---

# Funcionamiento interno

Este documento explica la arquitectura interna de FrankenPHP, centrándose en la gestión de hilos, la máquina de estados y la frontera CGO entre Go y C/PHP.

## Visión general de la arquitectura de FrankenPHP

FrankenPHP integra el intérprete de PHP directamente en Go mediante CGO. Cada ejecución de PHP se realiza en un hilo POSIX real (no en una goroutine) porque el modelo ZTS (Zend Thread Safety) de PHP lo requiere. Go orquesta estos hilos mediante una máquina de estados, mientras que C gestiona el ciclo de vida de la SAPI de PHP.

Las capas principales son:

1. **Capa Go** (archivos `*.go` del nivel superior como `frankenphp.go`, `phpthread.go`, `thread*.go`, `scaling.go`): gestión del pool de hilos, enrutamiento de solicitudes, autoescalado
2. **Capa C** (`frankenphp.c`, `frankenphp.h`): implementación de la SAPI de PHP, bucle de ejecución de scripts, gestión de superglobales
3. **Máquina de estados** (`internal/state/`): sincronización entre las goroutines de Go y los hilos de C

## Tipos de hilos de FrankenPHP

### Hilo principal (`phpmainthread.go`)

El hilo PHP principal (`phpMainThread`) inicializa el runtime de PHP:

1. Aplica las sobrescrituras de `php.ini`
2. Toma una instantánea del entorno (`main_thread_env`) para el aislamiento
3. Inicia el módulo SAPI de PHP
4. Señala al lado Go que está listo

Permanece vivo durante toda la vida del servidor. Todos los demás hilos se inician después de que señala `Ready`.

### Hilos regulares (`threadregular.go`)

Manejan los scripts PHP clásicos de una solicitud por invocación. Para cada solicitud:

1. Recibe una solicitud mediante `requestChan` o el canal compartido `regularRequestChan`
2. Devuelve el nombre de archivo del script desde `beforeScriptExecution()`
3. La capa C ejecuta el script PHP
4. `afterScriptExecution()` cierra el contexto de la solicitud

### Hilos de worker (`threadworker.go`)

Mantienen vivo un script PHP a lo largo de múltiples solicitudes. El script PHP llama a `frankenphp_handle_request()` en un bucle:

1. `beforeScriptExecution()` devuelve el nombre de archivo del script de worker
2. La capa C comienza a ejecutar el script PHP
3. El script PHP llama a `frankenphp_handle_request()`, que llama a `waitForWorkerRequest()` en Go
4. Go se bloquea hasta que llega una solicitud y luego prepara el contexto de la solicitud
5. La retrollamada de PHP maneja la solicitud
6. `go_frankenphp_finish_worker_request()` limpia el contexto de la solicitud
7. El script PHP vuelve al paso 3

Cuando el script termina, el worker se reinicia inmediatamente si había llegado a `frankenphp_handle_request()` al menos una vez (tanto si la salida fue limpia como si fue resultado de un error fatal). El retroceso exponencial solo se aplica a los fallos de inicio consecutivos, en los que el script termina antes de llegar siquiera a `frankenphp_handle_request()`.

## Máquina de estados de los hilos de FrankenPHP

Cada hilo tiene un `ThreadState` (definido en `internal/state/state.go`) que rige su ciclo de vida. La máquina de estados usa un `sync.RWMutex` para todas las transiciones de estado y un patrón de suscriptores basado en canales para las esperas bloqueantes.

### Estados de los hilos de FrankenPHP

```text
Lifecycle:        Reserved → BootRequested → Booting → Inactive → Ready ⇄ (processing)
                                                                    ↓
Shutdown:                                                     ShuttingDown → Done → Reserved
                                                                    ↑
Restart (admin/watcher):                                      Restarting → Yielding → Ready
                                                                    ↑
ZTS reboot (max_requests):                                    Rebooting → RebootReady → Ready
                                                                    ↑
Handler transition:                                       TransitionRequested → TransitionInProgress → TransitionComplete
```

El conjunto completo de estados está definido en `internal/state/state.go`:

| Estado                 | Descripción                                                                                                   |
| ---------------------- | ------------------------------------------------------------------------------------------------------------- |
| `Reserved`             | Ranura de hilo asignada pero no arrancada. Puede arrancarse bajo demanda.                                     |
| `BootRequested`        | El arranque se ha puesto en cola (por ejemplo, por el hilo principal), pero el hilo POSIX no ha comenzado.    |
| `Booting`              | El hilo POSIX subyacente está arrancando.                                                                     |
| `Inactive`             | El hilo está vivo pero no tiene ningún manejador asignado. Consumo mínimo de memoria.                         |
| `Ready`                | El hilo tiene un manejador y está listo para aceptar trabajo.                                                 |
| `ShuttingDown`         | El hilo se está deteniendo.                                                                                   |
| `Done`                 | El hilo se ha detenido por completo. Vuelve a `Reserved` para una posible reutilización.                      |
| `Restarting`           | El hilo de worker se está reiniciando (por ejemplo, mediante la API de administración o el observador de archivos). |
| `Yielding`             | El hilo de worker ha cedido el control y espera a ser reactivado.                                             |
| `Rebooting`            | El hilo de worker está saliendo del bucle C para un reinicio ZTS completo (por ejemplo, `max_requests`).      |
| `RebootReady`          | El hilo C ha terminado y el estado ZTS se ha limpiado; listo para crear un nuevo hilo C.                      |
| `TransitionRequested`  | Se ha solicitado un cambio de manejador desde el lado Go.                                                     |
| `TransitionInProgress` | El hilo C ha confirmado la solicitud de transición.                                                           |
| `TransitionComplete`   | El lado Go ha instalado el nuevo manejador.                                                                   |

### Operaciones clave de la máquina de estados

**`RequestSafeStateChange(nextState)`**: la forma principal en que las goroutines externas solicitan cambios de estado. Esta operación:

- Tiene éxito de forma atómica desde `Ready` o `Inactive` (bajo mutex)
- Devuelve `false` inmediatamente desde `ShuttingDown`, `Done` o `Reserved`
- Se bloquea y reintenta desde cualquier otro estado, esperando a `Ready`, `Inactive` o `ShuttingDown`

Esto garantiza la exclusión mutua: solo una de las operaciones `shutdown()`, `setHandler()` o `drainWorkerThreads()` puede tener éxito a la vez en un hilo determinado.

**`WaitFor(states...)`**: se bloquea hasta que el hilo alcanza uno de los estados especificados. Usa un patrón de suscriptores basado en canales para notificar de forma eficiente a quienes esperan.

**`Set(nextState)`**: cambio de estado incondicional. Lo usa el propio hilo (desde retrollamadas de C) para señalar transiciones de estado.

**`CompareAndSwap(compareTo, swapTo)`**: operación atómica de comparación e intercambio. Se usa para la inicialización del arranque.

### Protocolo de transición de manejador

Cuando un hilo necesita cambiar su manejador (por ejemplo, de inactivo a worker):

```text
Go side (setHandler)           C side (PHP thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  TransitionRequested)
close(drainChan)
                               detects drain
                               Set(TransitionInProgress)
WaitFor(TransitionInProgress)
  → unblocked                  WaitFor(TransitionComplete)
handler = newHandler
drainChan = make(chan struct{})
Set(TransitionComplete)
                                 → unblocked
                               newHandler.beforeScriptExecution()
```

Este protocolo garantiza que el puntero al manejador nunca se lea y escriba de forma concurrente.

### Protocolo de reinicio de workers

Cuando se reinician los workers (por ejemplo, mediante la API de administración):

```text
Go side (RestartWorkers)       C side (worker thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  Restarting)
close(drainChan)
                               detects drain in waitForWorkerRequest()
                               returns false → PHP script exits
                               beforeScriptExecution():
                                 state is Restarting →
                                 Set(Yielding)
WaitFor(Yielding)
  → unblocked                    WaitFor(Ready, ShuttingDown)
drainChan = make(chan struct{})
Set(Ready)
                                 → unblocked
                               beforeScriptExecution() recurse:
                                 state is Ready → normal execution
```

## Frontera CGO entre Go y PHP

### Funciones Go exportadas

El código C llama a funciones Go mediante exportaciones CGO. Las retrollamadas principales son:

| Función                                     | Se llama cuando                                       |
| ------------------------------------------- | ----------------------------------------------------- |
| `go_frankenphp_before_script_execution`     | El bucle C necesita el siguiente script a ejecutar    |
| `go_frankenphp_after_script_execution`      | El script PHP ha terminado de ejecutarse              |
| `go_frankenphp_worker_handle_request_start` | Se llama a `frankenphp_handle_request()` del worker   |
| `go_frankenphp_finish_worker_request`       | El manejador de solicitudes del worker ha retornado   |
| `go_ub_write`                               | PHP produce salida (`echo`, etc.)                     |
| `go_read_post`                              | PHP lee el cuerpo POST (`php://input`)                |
| `go_read_cookies`                           | PHP lee las cookies                                   |
| `go_write_headers`                          | PHP envía los encabezados de respuesta                |
| `go_sapi_flush`                             | PHP vacía el búfer de salida                          |
| `go_log_attrs`                              | PHP registra un mensaje estructurado                  |

Todas estas funciones reciben un parámetro `threadIndex` que identifica el hilo que realiza la llamada. Es una variable local al hilo en C (`__thread uintptr_t thread_index`) que se establece durante la inicialización del hilo.

### Bucle principal de los hilos C

Cada hilo PHP ejecuta `php_thread()` en `frankenphp.c`:

```c
// frankenphp.c: bucle principal de ejecución de scripts de php_thread()
while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
    php_request_startup();
    php_execute_script(&file_handle);
    php_request_shutdown();
    go_frankenphp_after_script_execution(thread_index, exit_status);
}
```

Los bailouts (errores fatales de PHP) son capturados por `zend_catch`, que marca el hilo como no saludable y fuerza la limpieza.

### Gestión de memoria a través de la frontera CGO

- **Cadenas Go → C**: `C.CString()` asigna memoria con `malloc()`. El lado C es responsable de liberarla (por ejemplo, `frankenphp_free_request_context()` libera los datos de las cookies).
- **Fijación (pinning) de cadenas Go**: `phpThread` (en `phpthread.go`) incorpora el [`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner) de Go. `thread.Pin()` / `thread.Unpin()` mantienen viva la memoria de Go referenciada desde C sin copiarla. La memoria del hilo se libera de esa fijación después de cada ejecución de script.
- **Memoria de PHP**: gestionada por el gestor de memoria de Zend (`emalloc`/`efree`). Se libera automáticamente al finalizar la solicitud.

## Autoescalado de hilos de FrankenPHP

FrankenPHP puede escalar automáticamente el número de hilos PHP según la demanda (`scaling.go`).

### Configuración del autoescalado

- `num_threads`: hilos iniciados en el arranque para las solicitudes que ningún worker atiende; los hilos de los workers se suman a ellos
- `max_threads`: número máximo de hilos permitidos, incluidos los workers y los hilos autoescalados

### Escalado ascendente

Una goroutine dedicada lee de un canal `scaleChan` sin búfer:

1. Un manejador de solicitudes no encuentra ningún hilo disponible
2. Envía el contexto de la solicitud a `scaleChan`
3. La goroutine de escalado comprueba:
   - ¿La solicitud ha estado detenida el tiempo suficiente? (mínimo 5 ms)
   - ¿El uso de CPU está por debajo del umbral? (80%)
   - ¿Se ha alcanzado el límite de hilos?
4. Si se superan todas las comprobaciones, se arranca y asigna un nuevo hilo

### Escalado descendente

Una goroutine independiente comprueba periódicamente (cada 5 s) si hay hilos autoescalados inactivos. Los hilos en estado `Ready` que llevan inactivos más de `maxIdleTime` (5 s por defecto) pasan a `Inactive` (hasta 10 por ciclo). No se detienen por completo: existe una ruta de código para ello, pero actualmente está deshabilitada porque algunas extensiones PECL tienen fugas de memoria e impiden que los hilos se detengan limpiamente.

## Aislamiento del entorno por hilo

FrankenPHP aísla las variables de entorno por hilo:

1. Al iniciar, el hilo principal toma una instantánea de `os.Environ()` en `main_thread_env` (una `HashTable` de PHP).
2. `$_SERVER` se construye a partir de una copia de `main_thread_env` más las variables específicas de la solicitud (en `frankenphp_register_server_vars`). Se reconstruye para cada solicitud, incluida cada iteración de un script de worker.
3. `$_ENV` se rellena a partir de la misma instantánea mediante el hook `php_import_environment_variables` de PHP. En modo regular, esto ocurre una vez por ejecución de script; en modo worker, ocurre una sola vez cuando se inicia el script de worker y **no** se reconstruye entre las solicitudes del worker, por lo que las escrituras en `$_ENV` se filtran entre solicitudes (consulta [Modo worker](worker.md)).
4. `frankenphp_getenv()` busca una variable en capas locales al hilo y gana la primera coincidencia: `sandboxed_env` (escrituras y eliminaciones de `putenv()`), `prepared_env` (el `env` de la solicitud actual, liberado después de cada solicitud del worker), `worker_env` (el `env` del script de worker, conservado para todas sus solicitudes) y, por último, `main_thread_env`. Las escrituras de `putenv()` solo llegan a `sandboxed_env` y **nunca** modifican el entorno global del proceso del sistema operativo, por lo que un valor establecido por una solicitud no es visible para el lado Go/Caddy, los procesos hijos (`proc_open`, `exec`, ...) ni otros hilos. Esto también evita condiciones de carrera en el entorno global de C.
5. `reset_sandboxed_environment()` libera `sandboxed_env` después de cada ejecución de script PHP. En modo regular, eso es por solicitud; en modo worker, solo se ejecuta cuando el propio script de worker termina, por lo que las escrituras de `putenv()` son visibles para las solicitudes posteriores del worker en el mismo hilo hasta que el script se reinicia.

## Flujo de las solicitudes (modo regular)

1. La solicitud HTTP llega a Caddy
2. El módulo Caddy de FrankenPHP resuelve la ruta del script PHP
3. Se crea un `frankenPHPContext` con la información de la solicitud y del script
4. El contexto se envía a un hilo regular disponible mediante `requestChan`
5. `beforeScriptExecution()` del hilo devuelve el nombre de archivo del script
6. La capa C ejecuta el script PHP
7. Durante la ejecución, las retrollamadas de Go gestionan la E/S (`go_ub_write`, `go_read_post`, etc.)
8. Después de la ejecución, `afterScriptExecution()` señala la finalización
9. La respuesta se envía al cliente

## Flujo de las solicitudes (modo worker)

1. La solicitud HTTP llega a Caddy
2. El módulo Caddy de FrankenPHP resuelve el worker para esta solicitud
3. Se crea un `frankenPHPContext`
4. El contexto se envía al `requestChan` del worker o al `requestChan` de un hilo específico
5. `waitForWorkerRequest()` del hilo de worker lo recibe
6. Se invoca la retrollamada de `frankenphp_handle_request()` de PHP
7. Después de que la retrollamada retorna, `go_frankenphp_finish_worker_request()` realiza la limpieza
8. El worker vuelve a `waitForWorkerRequest()`
