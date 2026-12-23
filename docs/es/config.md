---
title: Configurar FrankenPHP con Caddyfile, php.ini y variables de entorno
description: Configure FrankenPHP y Caddy mediante Caddyfile, JSON o variables de entorno, incluidos el ajuste del runtime de PHP, el modo worker, la observación de archivos y las opciones de los módulos.
---

# Configuración

FrankenPHP, Caddy así como los módulos [Mercure](mercure.md) y [Vulcain](https://vulcain.rocks) pueden configurarse usando [los formatos soportados por Caddy](https://caddyserver.com/docs/getting-started#your-first-config).

El formato más común es el `Caddyfile`, que es un formato de texto simple y legible.
Por defecto, FrankenPHP buscará un `Caddyfile` en el directorio actual.
Puede especificar una ruta personalizada con la opción `-c` o `--config`.

Un `Caddyfile` mínimo para servir una aplicación PHP se muestra a continuación:

```caddyfile
# El nombre de host al que responder
localhost

# Opcionalmente, el directorio desde el que servir archivos, por defecto es el directorio actual
#root public/
php_server
```

Un `Caddyfile` más avanzado que habilita más características y proporciona variables de entorno convenientes está disponible [en el repositorio de FrankenPHP](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile),
y con las imágenes de Docker.

PHP en sí puede configurarse [usando un archivo `php.ini`](https://www.php.net/manual/configuration.file.php).

Dependiendo de su método de instalación, FrankenPHP y el intérprete de PHP buscarán archivos de configuración en las ubicaciones descritas a continuación.

## Docker

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: el archivo de configuración principal
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: archivos de configuración adicionales que se cargan automáticamente

PHP:

- `php.ini`: `/usr/local/etc/php/php.ini` (no se proporciona ningún `php.ini` por defecto)
- archivos de configuración adicionales: `/usr/local/etc/php/conf.d/*.ini`
- extensiones de PHP: `/usr/local/lib/php/extensions/no-debug-zts-<YYYYMMDD>/`
- Debe copiar una plantilla oficial proporcionada por el proyecto PHP:

```dockerfile
FROM dunglas/frankenphp

# Producción:
RUN cp $PHP_INI_DIR/php.ini-production $PHP_INI_DIR/php.ini

# O desarrollo:
RUN cp $PHP_INI_DIR/php.ini-development $PHP_INI_DIR/php.ini
```

## Paquetes RPM y Debian

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: el archivo de configuración principal
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: archivos de configuración adicionales que se cargan automáticamente

PHP:

- `php.ini`: `/etc/php-zts/php.ini` (se proporciona un archivo `php.ini` con ajustes de producción por defecto)
- archivos de configuración adicionales: `/etc/php-zts/conf.d/*.ini`

## Binario estático

FrankenPHP:

- En el directorio de trabajo actual: `Caddyfile`

PHP:

- `php.ini`: El directorio en el que se ejecuta `frankenphp run` o `frankenphp php-server`, luego `/etc/frankenphp/php.ini`
- archivos de configuración adicionales: `/etc/frankenphp/php.d/*.ini`
- extensiones de PHP: no pueden cargarse, debe incluirlas en el binario mismo
- copie uno de `php.ini-production` o `php.ini-development` proporcionados [en las fuentes de PHP](https://github.com/php/php-src/).

## Configuración de Caddyfile

Las directivas `php_server` o `php` [de HTTP](https://caddyserver.com/docs/caddyfile/concepts#directives) pueden usarse dentro de los bloques de sitio para servir su aplicación PHP.

Ejemplo mínimo:

```caddyfile
localhost {
	# Habilitar compresión (opcional)
	encode zstd br gzip
	# Ejecutar archivos PHP en el directorio actual y servir activos
	php_server
}
```

También puede configurar explícitamente FrankenPHP usando la [opción global](https://caddyserver.com/docs/caddyfile/concepts#global-options) `frankenphp`:

```caddyfile
{
	frankenphp {
		num_threads <num_threads> # Establece el número de hilos de PHP a iniciar para las solicitudes que ningún worker atiende; los hilos de los workers se suman a ellos. Por defecto: lo que queda de 2x el número de CPUs disponibles una vez que los workers tienen sus hilos, y uno como mínimo.
		max_threads <num_threads> # Limita cuántos hilos de PHP pueden ejecutarse a la vez, incluidos los workers. Por defecto: los hilos iniciados en el arranque. Puede establecerse como 'auto'.
		max_wait_time <duration> # Establece el tiempo máximo que una solicitud puede esperar por un hilo de PHP libre antes de agotar el tiempo de espera. Por defecto: deshabilitado.
		max_idle_time <duration> # Establece el tiempo máximo que un hilo autoescalado puede estar inactivo antes de ser desactivado. Por defecto: 5s.
		max_requests <num> # (experimental) Establece el número máximo de solicitudes que un hilo de PHP manejará antes de ser reiniciado, útil para mitigar fugas de memoria. Se aplica tanto a los hilos regulares como a los de worker. Por defecto: 0 (ilimitado).
		php_ini <key> <value> # Establece una directiva php.ini. Puede usarse varias veces para establecer múltiples directivas.
		worker {
			file <path> # Establece la ruta al script del worker.
			num <num> # Establece el número de hilos de PHP para iniciar, por defecto es 2x el número de CPUs disponibles.
			env <key> <value> # Establece una variable de entorno adicional con el valor dado. Puede especificarse más de una vez para múltiples variables de entorno.
			watch <path> # Establece la ruta para observar cambios en archivos. Puede especificarse más de una vez para múltiples rutas.
			name <name> # Establece el nombre del worker, usado en logs y métricas. Por defecto: ruta absoluta del archivo del worker
			max_consecutive_failures <num> # Establece el número máximo de fallos consecutivos antes de que el worker se considere no saludable, -1 significa que el worker siempre se reiniciará. Por defecto: 6.
		}
	}
}

# ...
```

Alternativamente, puede usar la forma corta de una línea de la opción `worker`:

```caddyfile
{
	frankenphp {
		worker <file> <num>
	}
}

# ...
```

También puede definir múltiples workers si sirve múltiples aplicaciones en el mismo servidor:

```caddyfile
app.example.com {
    root /path/to/app/public
	php_server {
		root /path/to/app/public # permite un mejor almacenamiento en caché
		worker index.php <num>
	}
}

other.example.com {
    root /path/to/other/public
	php_server {
		root /path/to/other/public
		worker index.php <num>
	}
}

# ...
```

Usar la directiva `php_server` es generalmente lo que necesita,
pero si necesita un control total, puede usar la directiva de bajo nivel `php`.
La directiva `php` pasa toda la entrada a PHP, en lugar de verificar primero si
es un archivo PHP o no. Lea más sobre esto en la [página de rendimiento](performance.md#try_files).
Una solicitud cuya ruta no contiene ninguna de las extensiones de `split_path` recibe un 404, salvo que un worker la maneje.

Usar la directiva `php_server` es equivalente a esta configuración:

```caddyfile
route {
	# Agrega barra final para solicitudes de directorio
	@canonicalPath {
		file {path}/index.php
		not path */
	}
	redir @canonicalPath ./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query} 308
	# Si el archivo solicitado no existe, intenta archivos índice
	@indexFiles file {
		try_files {path} {path}/index.php index.php
		split_path .php
	}
	rewrite @indexFiles {http.matchers.file.relative}
	# ¡FrankenPHP!
	@phpFiles path *.php
	php @phpFiles
	file_server
}
```

Las directivas `php_server` y `php` tienen las siguientes opciones:

```caddyfile
php_server [<matcher>] {
	root <directory> # Establece la carpeta raíz del sitio. Por defecto: directiva `root`.
	split_path <delim...> # Establece las subcadenas para dividir la URI en dos partes. La primera subcadena coincidente que termine un segmento de la ruta se usará para dividir la "información de ruta" del path. La primera parte se sufija con la subcadena coincidente y se asumirá como el nombre del recurso real (script CGI). La segunda parte se establecerá como PATH_INFO para que el script la use. Por defecto: `.php`
	resolve_root_symlink false # Desactiva la resolución del directorio `root` a su valor real evaluando un enlace simbólico, si existe (habilitado por defecto).
	name <name> # Establece el nombre de este servidor, usado para atribuirle workers, métricas y logs. Por defecto: el primer matcher de host de la ruta que lo contiene, o la primera dirección de escucha.
	env <key> <value> # Establece una variable de entorno adicional con el valor dado. Puede especificarse más de una vez para múltiples variables de entorno.
	file_server off # Desactiva la directiva incorporada file_server.
	file_server { # Configura la directiva incorporada file_server. Acepta todas las opciones de file_server excepto root, por ejemplo `precompressed zstd br gzip`.
		<options...>
	}
	request_body_timeout <duration> # Establece un tiempo límite de inactividad para la lectura del cuerpo de la solicitud: un cliente estancado (slow POST) se corta con un 408 y el script no se ejecuta con el cuerpo parcial, mientras que una subida constante de cualquier tamaño se completa. Por defecto: 60s. Establézcalo en 0 para deshabilitarlo.
	worker { # Crea un worker específico para este servidor. Puede especificarse más de una vez para múltiples workers.
		file <path> # Establece la ruta al script del worker, puede ser relativa a la raíz de php_server
		num <num> # Establece el número de hilos de PHP para iniciar, por defecto es 2x el número de CPUs disponibles.
		name <name> # Establece el nombre para el worker, usado en logs y métricas. Por defecto: ruta absoluta del archivo del worker. Se le añade un número como sufijo si el nombre ya está en uso.
		watch <path> # Establece la ruta para observar cambios en archivos. Puede especificarse más de una vez para múltiples rutas.
		env <key> <value> # Establece una variable de entorno adicional con el valor dado. Puede especificarse más de una vez para múltiples variables de entorno. Las variables de entorno para este worker también se heredan del php_server padre, pero pueden sobrescribirse aquí.
		match <path> # hace coincidir el worker con un patrón de ruta. Anula try_files y solo puede usarse en la directiva php_server.
	}
	worker <other_file> <num> # También puede usar la forma corta como en el bloque global frankenphp.
}
```

### Observando cambios en archivos

Dado que los workers solo inician su aplicación una vez y la mantienen en memoria, cualquier cambio
en sus archivos PHP no se reflejará inmediatamente.

Los workers pueden reiniciarse al cambiar archivos mediante la directiva `watch`.
Esto es útil para entornos de desarrollo.

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch
		}
	}
}
```

Esta función se utiliza frecuentemente en combinación con [hot reload](hot-reload.md).

Si el directorio `watch` no está especificado, retrocederá a `./**/*.{env,php,twig,yaml,yml}`,
lo cual vigila todos los archivos `.env`, `.php`, `.twig`, `.yaml` y `.yml` en el directorio y subdirectorios
donde se inició el proceso de FrankenPHP. También puede especificar uno o más directorios mediante un
[patrón de nombres de ficheros de shell](https://pkg.go.dev/path/filepath#Match):

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch /path/to/app # observa todos los archivos en todos los subdirectorios de /path/to/app
			watch /path/to/app/*.php # observa archivos que terminan en .php en /path/to/app
			watch /path/to/app/**/*.php # observa archivos PHP en /path/to/app y subdirectorios
			watch /path/to/app/**/*.{php,twig} # observa archivos PHP y Twig en /path/to/app y subdirectorios
		}
	}
}
```

- El patrón `**` significa observación recursiva
- Los directorios también pueden ser relativos (al lugar donde se inicia el proceso de FrankenPHP)
- Si tiene múltiples workers definidos, todos ellos se reiniciarán cuando cambie un archivo
- Tenga cuidado al observar archivos que se crean en tiempo de ejecución (como logs) ya que podrían causar reinicios no deseados de workers.

El observador de archivos se basa en [e-dant/watcher](https://github.com/e-dant/watcher).

## Coincidencia del worker con una ruta

En aplicaciones PHP tradicionales, los scripts siempre se colocan en el directorio público.
Esto también es cierto para los scripts de workers, que se tratan como cualquier otro script PHP.
Si desea colocar el script del worker fuera del directorio público, puede hacerlo mediante la directiva `match`.

La directiva `match` es una alternativa optimizada a `try_files` solo disponible dentro de `php_server` y `php`.
El siguiente ejemplo siempre servirá un archivo en el directorio público si está presente
y de lo contrario reenviará la solicitud al worker que coincida con el patrón de ruta.

```caddyfile
php_server {
	worker {
		file /path/to/worker.php # el archivo puede estar fuera de la ruta pública
		match /api/* # todas las solicitudes que comiencen con /api/ serán manejadas por este worker
	}
}
```

Cuando `match` dirige una solicitud a un worker, `PATH_INFO` y `DOCUMENT_URI` siempre están vacíos. `SCRIPT_NAME` y `PHP_SELF` indican el script del worker cuando este se encuentra dentro de la raíz de documentos, y están vacíos en caso contrario.

## Reiniciar los hilos después de un número de solicitudes (experimental)

FrankenPHP puede reiniciar automáticamente los hilos de PHP después de que hayan manejado un número determinado de solicitudes.
Cuando un hilo alcanza el límite, se reinicia por completo,
limpiando toda la memoria y el estado. Los demás hilos continúan atendiendo solicitudes durante el reinicio.

Si observa que la memoria crece con el tiempo, la solución ideal es informar de la fuga
al responsable de la extensión o biblioteca en cuestión.
Pero cuando la corrección depende de un tercero que no controla,
`max_requests` proporciona una solución provisional pragmática, y con suerte temporal, para producción:

```caddyfile
{
	frankenphp {
		max_requests 500
	}
}
```

## Variables de entorno

Las siguientes variables de entorno pueden usarse para inyectar directivas de Caddy en el `Caddyfile` sin modificarlo:

- `SERVER_NAME`: cambia [las direcciones en las que escuchar](https://caddyserver.com/docs/caddyfile/concepts#addresses), los nombres de host proporcionados también se usarán para el certificado TLS generado
- `SERVER_ROOT`: cambia el directorio raíz del sitio, por defecto es `public/`
- `CADDY_GLOBAL_OPTIONS`: inyecta [opciones globales](https://caddyserver.com/docs/caddyfile/options)
- `FRANKENPHP_CONFIG`: inyecta configuración bajo la directiva `frankenphp`

Al igual que en FPM y SAPIs CLI, las variables de entorno se exponen por defecto en la superglobal `$_SERVER`.

El valor `S` de [la directiva `variables_order` de PHP](https://www.php.net/manual/ini.core.php#ini.variables-order) siempre es equivalente a `ES` independientemente de la ubicación de `E` en otro lugar de esta directiva.

## Configuración de PHP

Para cargar [archivos de configuración adicionales de PHP](https://www.php.net/manual/configuration.file.php#configuration.file.scan),
puede usarse la variable de entorno `PHP_INI_SCAN_DIR`.
Cuando se establece, PHP cargará todos los archivos con la extensión `.ini` presentes en los directorios dados.

También puede cambiar la configuración de PHP usando la directiva `php_ini` en el `Caddyfile`:

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M

        # o

        php_ini {
            memory_limit 256M
            max_execution_time 15
        }
    }
}
```

### Deshabilitar HTTPS

Por defecto, FrankenPHP habilitará automáticamente HTTPS para todos los nombres de host, incluyendo `localhost`.
Si desea deshabilitar HTTPS (por ejemplo en un entorno de desarrollo), puede establecer la variable de entorno `SERVER_NAME` a `http://` o `:80`.

Alternativamente, puede usar todos los otros métodos descritos en la [documentación de Caddy](https://caddyserver.com/docs/automatic-https#activation).

Si desea usar HTTPS con la dirección IP `127.0.0.1` en lugar del nombre de host `localhost`, lea la sección de [problemas conocidos](known-issues.md#usar-https127001-con-docker).

### Dúplex completo (HTTP/1)

Al usar HTTP/1.x, puede ser deseable habilitar el modo dúplex completo para permitir escribir una respuesta antes de que se haya leído todo el cuerpo
(por ejemplo: [Mercure](mercure.md), WebSocket, Eventos enviados por el servidor, etc.).

Esta es una configuración opcional que debe agregarse a las opciones globales en el `Caddyfile`:

```caddyfile
{
  servers {
    enable_full_duplex
  }
}
```

> [!CAUTION]
>
> Habilitar esta opción puede causar que clientes HTTP/1.x antiguos que no soportan dúplex completo se bloqueen.

Esto también puede configurarse usando la configuración de entorno `CADDY_GLOBAL_OPTIONS`:

```sh
CADDY_GLOBAL_OPTIONS="servers {
  enable_full_duplex
}"
```

Puede encontrar más información sobre esta configuración en la [documentación de Caddy](https://caddyserver.com/docs/caddyfile/options#enable-full-duplex).

### Límite de tamaño del cuerpo de la solicitud

Para limitar el tamaño de los cuerpos de las solicitudes, use la directiva [`request_body`](https://caddyserver.com/docs/caddyfile/directives/request_body):

```caddyfile
request_body {
	max_size 10MB
}
```

Las solicitudes con un cuerpo mayor reciben una respuesta `413 Request Entity Too Large`.
Si PHP lee el cuerpo antes de que comience el script (solicitudes `POST` con un `Content-Type`, como formularios y subidas de archivos), el script no se ejecuta.
Si el script lee el cuerpo por sí mismo, mediante `php://input` o `request_parse_body()`, la lectura lanza una `FrankenPHP\RequestBodyTooLargeException` cuando se alcanza el límite, por lo que un cuerpo truncado nunca se confunde con uno completo.

### Cuerpos de solicitud incompletos

Si el cuerpo no puede leerse por completo (el cliente cierra la conexión antes del final del cuerpo, el cuerpo termina antes del `Content-Length` anunciado, un cuerpo fragmentado (chunked) no está terminado, se restablece un flujo HTTP/2 o HTTP/3, o vence `request_body_timeout`), FrankenPHP rechaza la solicitud con una respuesta `400 Bad Request`, o `408 Request Timeout` si se agota el tiempo de espera.
Si PHP lee el cuerpo antes de que comience el script, el script no se ejecuta.
Si el script lee el cuerpo por sí mismo, mediante `php://input` o `request_parse_body()`, la lectura lanza una `FrankenPHP\RequestBodyIncompleteException`, por lo que un cuerpo truncado nunca se confunde con uno completo. Si aún no se ha enviado ningún encabezado, la respuesta 400 o 408 reemplaza la salida del script.
`FrankenPHP\RequestBodyIncompleteException` y `FrankenPHP\RequestBodyTooLargeException` extienden ambas `FrankenPHP\RequestBodyException`, por lo que un solo `catch` maneja las dos. Después de cualquiera de ellas, `php://input` se lee como una cadena vacía.

## Habilitar el modo de depuración

Al usar la imagen de Docker, establezca la variable de entorno `CADDY_GLOBAL_OPTIONS` a `debug` para habilitar el modo de depuración:

```console
docker run -v $PWD:/app/public \
    -e CADDY_GLOBAL_OPTIONS=debug \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Autocompletado del shell

FrankenPHP incluye soporte de autocompletado para Bash, Zsh, Fish y PowerShell. Esto habilita el autocompletado de todos los comandos (incluidos los comandos personalizados como `php-server`, `php-cli` y `extension-init`) y sus opciones.

### Bash

Para cargar el autocompletado en su sesión de shell actual:

```console
source <(frankenphp completion bash)
```

Para cargar el autocompletado en cada nueva sesión, ejecute:

**Linux:**

```console
frankenphp completion bash > /usr/share/bash-completion/completions/frankenphp
```

**macOS:**

```console
frankenphp completion bash > $(brew --prefix)/share/bash-completion/completions/frankenphp
```

### Zsh

Si el autocompletado del shell aún no está habilitado en su entorno, deberá habilitarlo. Puede ejecutar lo siguiente una vez:

```console
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

Para cargar el autocompletado en cada sesión, ejecute una vez:

```console
frankenphp completion zsh > "${fpath[1]}/_frankenphp"
```

Deberá iniciar un nuevo shell para que esta configuración surta efecto.

### Fish

Para cargar el autocompletado en su sesión de shell actual:

```console
frankenphp completion fish | source
```

Para cargar el autocompletado en cada nueva sesión, ejecute una vez:

```console
frankenphp completion fish > ~/.config/fish/completions/frankenphp.fish
```

### PowerShell

Para cargar el autocompletado en su sesión de shell actual:

```powershell
frankenphp completion powershell | Out-String | Invoke-Expression
```

Para cargar el autocompletado en cada nueva sesión, ejecute una vez:

```powershell
frankenphp completion powershell | Out-File -FilePath (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")
Add-Content -Path $PROFILE -Value '. (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")'
```

Deberá iniciar un nuevo shell para que esta configuración surta efecto.
