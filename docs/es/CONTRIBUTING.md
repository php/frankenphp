# Contribuir

Para una visión general de la arquitectura de FrankenPHP (tipos de hilos, máquina de estados, frontera CGO, flujo de las solicitudes), consulte la [documentación del funcionamiento interno](internals.md).

## Compilar PHP

### Con Docker (Linux)

Construya la imagen Docker de desarrollo:

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

La imagen contiene las herramientas de desarrollo habituales (Go, GDB, Valgrind...) y utiliza las siguientes ubicaciones de configuración de PHP:

- php.ini: `/etc/frankenphp/php.ini` Se proporciona un archivo php.ini con ajustes preestablecidos de desarrollo por defecto.
- archivos de configuración adicionales: `/etc/frankenphp/php.d/*.ini`
- extensiones php: `/usr/lib/frankenphp/modules/`

Si su versión de Docker es inferior a 23.0, la construcción fallará debido a un [problema de patrón](https://github.com/moby/moby/pull/42676) en `.dockerignore`. Agregue los directorios a `.dockerignore`:

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### Sin Docker (Linux y macOS)

[Siga las instrucciones para compilar desde las fuentes](compile.md) y pase la bandera de configuración `--debug`.

## Ejecutar la suite de pruebas

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Módulo Caddy

Construir Caddy con el módulo FrankenPHP:

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

Ejecutar Caddy con el módulo FrankenPHP:

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

El servidor está configurado para escuchar en la dirección `127.0.0.1:80`:

> [!NOTE]
>
> Si está usando Docker, deberá enlazar el puerto 80 del contenedor o ejecutar desde dentro del contenedor.

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## Servidor de prueba mínimo

Construir el servidor de prueba mínimo:

```console
cd internal/testserver/
go build
cd ../../
```

Iniciar el servidor de prueba:

```console
cd testdata/
../internal/testserver/testserver
```

El servidor está configurado para escuchar en la dirección `127.0.0.1:8080`:

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Desarrollo en Windows

1. Configure Git para que use siempre finales de línea `lf`

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. Instale Visual Studio, Git y Go:

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. Instale vcpkg:

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [Descargue la última versión de la biblioteca watcher para Windows](https://github.com/e-dant/watcher/releases) y extráigala en un directorio llamado `C:\watcher`
5. [Descargue la última versión **Thread Safe** de PHP y del SDK de PHP para Windows](https://windows.php.net/download/) y extráigalas en directorios llamados `C:\php` y `C:\php-devel`
6. Clone el repositorio Git de FrankenPHP:

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. Instale las dependencias:

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. Configure las variables de entorno necesarias (PowerShell):

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. Ejecute las pruebas:

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. Compile el binario:

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## Construir localmente las imágenes Docker

Mostrar el plan de compilación:

```console
docker buildx bake -f docker-bake.hcl --print
```

Construir localmente las imágenes FrankenPHP para amd64:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

Construir localmente las imágenes FrankenPHP para arm64:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

Construir desde cero las imágenes FrankenPHP para arm64 y amd64 y subirlas a Docker Hub:

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## Depurar errores de segmentación con las compilaciones estáticas

1. Descargue la versión de depuración del binario FrankenPHP desde GitHub o cree su propia compilación estática incluyendo símbolos de depuración:

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. Reemplace su versión actual de `frankenphp` por el ejecutable de depuración de FrankenPHP.
3. Inicie FrankenPHP como de costumbre (alternativamente, puede iniciar FrankenPHP directamente con GDB: `gdb --args frankenphp run`).
4. Adjunte el proceso con GDB:

   ```console
   gdb -p `pidof frankenphp`
   ```

5. Si es necesario, escriba `continue` en el shell de GDB.
6. Haga que FrankenPHP falle.
7. Escriba `bt` en el shell de GDB.
8. Copie la salida.

## Depurar errores de segmentación en GitHub Actions

1. Abrir `.github/workflows/tests.yml`
2. Activar los símbolos de depuración de la biblioteca PHP:

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. Activar `tmate` para conectarse al contenedor:

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. Conectarse al contenedor.
5. Abrir `frankenphp.go`.
6. Activar `cgosymbolizer`:

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. Descargar el módulo: `go get`.
8. Dentro del contenedor, puede usar GDB y similares:

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. Cuando el error esté corregido, revierta todos los cambios.

## Configuración del entorno de desarrollo (WSL/Unix)

### Configuración inicial

Siga las instrucciones para [compilar desde las fuentes](compile.md).
Los pasos asumen el siguiente entorno:

- Go instalado en `/usr/local/go`
- Fuentes de PHP clonadas en `~/php-src`
- PHP compilado en: `/usr/local/bin/php`
- Fuentes de FrankenPHP clonadas en `~/frankenphp`

### Configuración de CLion para el desarrollo del código de enlace CGO y de las fuentes de PHP

1. Instale CLion (en su sistema operativo anfitrión)

   - Descárguelo desde [JetBrains](https://www.jetbrains.com/clion/download/)
   - Inícielo (si está en Windows, en WSL):

     ```bash
     clion &>/dev/null
     ```

2. Abra el proyecto en CLion

   - Abra CLion → Open → Seleccione el directorio `~/frankenphp`
   - Agregue una cadena de compilación: Settings → Build, Execution, Deployment → Custom Build Targets
   - Seleccione cualquier Build Target y, en `Build`, configure una External Tool (llámela, por ejemplo, go build)
   - Prepare un script envoltorio que compile frankenphp por usted, llamado `go_compile_frankenphp.sh`

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - En Program, seleccione `go_compile_frankenphp.sh`
   - Deje Arguments en blanco
   - Working Directory: `~/frankenphp/caddy/frankenphp`

3. Configure los Run Targets

   - Vaya a Run → Edit Configurations
   - Cree:
     - frankenphp:
       - Type: Native Application
       - Target: seleccione el target `go build` que creó
       - Executable: `~/frankenphp/caddy/frankenphp/frankenphp`
       - Arguments: los argumentos con los que quiere iniciar frankenphp, por ejemplo `php-cli test.php`

4. Depure archivos Go desde CLion

   - Haga clic derecho en un archivo \*.go en la vista Project de la izquierda
   - Override file type → C/C++

   Ahora puede colocar puntos de interrupción en archivos C, C++ y Go.
   Para obtener el resaltado de sintaxis de las importaciones de php-src, es posible que deba indicar a CLion las rutas de inclusión. Cree un
   archivo `compile_flags.txt` en `~/frankenphp` con el siguiente contenido:

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### Configuración de GoLand para el desarrollo de FrankenPHP

Use GoLand para el desarrollo principal en Go, pero tenga en cuenta que su depurador no puede depurar código C.

1. Instale GoLand (en su sistema operativo anfitrión)

   - Descárguelo desde [JetBrains](https://www.jetbrains.com/go/download/)

     ```bash
     goland &>/dev/null
     ```

2. Abra el proyecto en GoLand

   - Inicie GoLand → Open → Seleccione el directorio `~/frankenphp`

---

### Configuración de Go

- Seleccione Go Build
  - Name `frankenphp`
  - Run kind: Directory
- Directory: `~/frankenphp/caddy/frankenphp`
- Output directory: `~/frankenphp/caddy/frankenphp`
- Working directory: `~/frankenphp/caddy/frankenphp`
- Environment (ajústelo según la salida de $(php-config ...)):
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Program arguments: por ejemplo `php-cli -i`

Para depurar archivos C desde GoLand

- Haga clic derecho en un archivo \*.c en la vista Project de la izquierda
- Override file type → Go

Ahora puede colocar puntos de interrupción en archivos C, C++ y Go.

---

### Configuración de GoLand en Windows

1. Siga la [sección Desarrollo en Windows](#desarrollo-en-windows)

2. Instale GoLand

   - Descárguelo desde [JetBrains](https://www.jetbrains.com/go/download/)
   - Inicie GoLand

3. Abra el proyecto en GoLand

   - Seleccione **Open** → Elija el directorio donde clonó `frankenphp`

4. Configure Go Build

   - Vaya a **Run** → **Edit Configurations**
   - Haga clic en **+** y seleccione **Go Build**
   - Name: `frankenphp`
   - Run kind: **Directory**
   - Directory: `.\caddy\frankenphp`
   - Output directory: `.\caddy\frankenphp`
   - Working directory: `.\caddy\frankenphp`
   - Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Environment variables: consulte la [sección Desarrollo en Windows](#desarrollo-en-windows)
   - Program arguments: por ejemplo `php-server`

---

### Notas de depuración e integración

- Use CLion para depurar el funcionamiento interno de PHP y el código de enlace `cgo`
- Use GoLand para el desarrollo principal en Go y su depuración
- FrankenPHP puede agregarse como configuración de ejecución en CLion para una depuración C/Go unificada si es necesario, pero el resaltado de sintaxis no funcionará en los archivos Go

## Recursos diversos para el desarrollo

- [Integración de PHP en uWSGI](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [Integración de PHP en NGINX Unit](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [Integración de PHP en Go (go-php)](https://github.com/deuill/go-php)
- [Integración de PHP en Go (GoEmPHP)](https://github.com/mikespook/goemphp)
- [Integración de PHP en C++](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [Extending and Embedding PHP por Sara Golemon](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [¿Qué es TSRMLS_CC, exactamente?](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [Bindings SDL](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Recursos relacionados con Docker

- [Definición del archivo Bake](https://docs.docker.com/build/customize/bake/file-definition/)
- [`docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## Comando útil

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## Traducir la documentación

Para traducir la documentación y el sitio a un nuevo idioma, siga estos pasos:

1. Cree un nuevo directorio con el código ISO de 2 caracteres del idioma en el directorio `docs/` de este repositorio.
2. Copie todos los archivos `.md` de la raíz del directorio `docs/` al nuevo directorio (siempre use la versión en inglés como fuente de traducción, ya que siempre está actualizada).
3. Copie los archivos `README.md` y `CONTRIBUTING.md` del directorio raíz al nuevo directorio.
4. Traduzca el contenido de los archivos, pero no cambie los nombres de los archivos, tampoco traduzca las cadenas que comiencen por `> [!` (es un marcado especial para GitHub).
5. Cree una Pull Request con las traducciones.
6. En el [repositorio del sitio](https://github.com/dunglas/frankenphp-website/tree/main), copie y traduzca los archivos de traducción en los directorios `content/`, `data/` y `i18n/`.
7. Traduzca los valores en el archivo YAML creado.
8. Abra una Pull Request en el repositorio del sitio.
