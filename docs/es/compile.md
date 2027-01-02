---
title: Compilar FrankenPHP desde las fuentes con libphp.so
description: Compile FrankenPHP desde las fuentes en Linux, macOS, FreeBSD y Windows, enlazando PHP como biblioteca compartida mediante xcaddy o go build, y agregue módulos de Caddy y extensiones personalizados.
---

# Compilar desde fuentes

Este documento explica cómo crear un binario de FrankenPHP que cargará PHP como una biblioteca compartida.
Esta es la forma recomendada.

Alternativamente, [las compilaciones estáticas y mayormente estáticas](static.md) también pueden ser creadas.

> [!NOTE]
>
> Para compilar FrankenPHP en Windows, siga [la sección de desarrollo en Windows de la documentación de contribución](https://frankenphp.dev/docs/contributing/#windows-development).

## Instalar PHP

FrankenPHP es compatible con PHP 8.2 y superior.

Solo las [versiones de PHP respaldadas por el proyecto PHP](https://www.php.net/supported-versions.php) son compatibles, y solo su última versión de parche: PHP incluye correcciones de errores y seguridad en las nuevas versiones de parche.

### Con Homebrew (Linux y Mac)

La forma más sencilla de instalar una versión de libphp compatible con FrankenPHP es usar los paquetes ZTS proporcionados por [Homebrew PHP](https://github.com/shivammathur/homebrew-php).

Primero, si no lo ha hecho ya, instale [Homebrew](https://brew.sh).

Luego, instale la variante ZTS de PHP, Brotli (opcional, para soporte de compresión) y watcher (opcional, para detección de cambios en archivos):

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### Compilando PHP

Alternativamente, puede compilar PHP desde las fuentes con las opciones necesarias para FrankenPHP siguiendo estos pasos.

Primero, [obtenga las fuentes de PHP](https://www.php.net/downloads.php) y extráigalas:

```console
tar xf php-*
cd php-*/
```

Luego, ejecute el script `configure` con las opciones necesarias para su plataforma.
Las siguientes banderas de `./configure` son obligatorias, pero puede agregar otras, por ejemplo, para compilar extensiones o características adicionales.

#### Linux y FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

Use el administrador de paquetes [Homebrew](https://brew.sh/) para instalar las dependencias requeridas y opcionales:

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

Luego ejecute el script de configuración:

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### Compilar PHP

Finalmente, compile e instale PHP:

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## Instalar dependencias opcionales

Algunas características de FrankenPHP dependen de dependencias opcionales del sistema que deben instalarse.
Alternativamente, estas características pueden deshabilitarse pasando etiquetas de compilación al compilador de Go.

| Característica                        | Dependencia                                                                                                   | Etiqueta de compilación para deshabilitarla |
| ------------------------------------- | ------------------------------------------------------------------------------------------------------------ | ------------------------------------------- |
| Compresión Brotli                     | [Brotli](https://github.com/google/brotli)                                                                   | nobrotli                                    |
| Reiniciar workers al cambiar archivos | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                        | nowatcher                                   |
| [Mercure](mercure.md)                 | [Biblioteca de Go para Mercure](https://pkg.go.dev/github.com/dunglas/mercure) (instalada automáticamente, con licencia AGPL) | nomercure                                   |

## Compilar la aplicación de Go

Ahora puede construir el binario final.

### Usando xcaddy

La forma recomendada es usar [xcaddy](https://github.com/caddyserver/xcaddy) para compilar FrankenPHP.
`xcaddy` también facilita agregar [módulos de Caddy personalizados](https://caddyserver.com/docs/modules/) y extensiones de FrankenPHP:

```console
CGO_ENABLED=1 \
XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
CGO_CFLAGS=$(php-config --includes) \
CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
xcaddy build \
    --output frankenphp \
    --with github.com/dunglas/frankenphp/caddy \
    --with github.com/dunglas/mercure/caddy \
    --with github.com/dunglas/vulcain/caddy \
    --with github.com/dunglas/caddy-cbrotli
    # Agregue módulos adicionales de Caddy y extensiones de FrankenPHP aquí
    # opcionalmente, si desea compilar desde sus fuentes de frankenphp:
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

Para compilar sin Brotli, agregue `nobrotli` a `XCADDY_GO_BUILD_FLAGS` y elimine
`--with github.com/dunglas/caddy-cbrotli` del comando anterior.
La etiqueta de compilación deshabilita el soporte de Brotli de FrankenPHP, pero no elimina los módulos de Caddy incluidos explícitamente.
Mantener el módulo `caddy-cbrotli` todavía requiere la biblioteca Brotli, incluso con `nobrotli`.

> [!TIP]
>
> Si está usando musl libc (el valor predeterminado en Alpine Linux) y Symfony,
> es posible que deba aumentar el tamaño de la pila predeterminado.
> De lo contrario, podría obtener errores como `PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression`
>
> Para hacerlo, cambie la variable de entorno `XCADDY_GO_BUILD_FLAGS` a algo como
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> (cambie el valor del tamaño de la pila según las necesidades de su aplicación).

### Sin xcaddy

Alternativamente, es posible compilar FrankenPHP sin `xcaddy` usando el comando `go` directamente:

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

Para compilar sin Brotli, agregue `nobrotli` a la lista `-tags` anterior.
Esto también excluye el módulo Brotli de Caddy importado por el comando integrado, por lo que la biblioteca Brotli no es necesaria.
