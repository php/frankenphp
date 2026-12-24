---
title: Desplegar FrankenPHP en producción
description: Despliega una aplicación PHP en producción con FrankenPHP y Docker Compose en un único servidor Linux, incluidas las configuraciones de TLS, proxy inverso y múltiples nodos, o de forma nativa en Windows.
---

# Despliegue en producción

En este tutorial, aprenderemos cómo desplegar una aplicación PHP en un único servidor usando Docker Compose.

Si estás usando Symfony, consulta la documentación "[Despliegue en producción](https://github.com/dunglas/symfony-docker/blob/main/docs/production.md)" del proyecto Symfony Docker (que usa FrankenPHP).

Si estás usando API Platform (que también usa FrankenPHP), consulta [la documentación de despliegue del framework](https://api-platform.com/docs/deployment/).

## Preparando tu aplicación

Primero, crea un archivo `Dockerfile` en el directorio raíz de tu proyecto PHP:

```dockerfile
FROM dunglas/frankenphp

# Asegúrate de reemplazar "your-domain-name.example.com" por tu nombre de dominio
ENV SERVER_NAME=your-domain-name.example.com
# Si quieres deshabilitar HTTPS, usa este valor en su lugar:
#ENV SERVER_NAME=:80

# Si tu proyecto no usa el directorio "public" como raíz web, puedes establecerlo aquí:
# ENV SERVER_ROOT=web/

# Habilitar configuración de producción de PHP
RUN mv "$PHP_INI_DIR/php.ini-production" "$PHP_INI_DIR/php.ini"

# Copiar los archivos PHP de tu proyecto en el directorio público
COPY . /app/public
# Si usas Symfony o Laravel, necesitas copiar todo el proyecto en su lugar:
#COPY . /app
```

Consulta "[Construyendo una imagen Docker personalizada](docker.md)" para más detalles y opciones,
y para aprender cómo personalizar la configuración, instalar extensiones PHP y módulos de Caddy.

Si tu proyecto usa Composer,
asegúrate de incluirlo en la imagen Docker e instalar tus dependencias.

Luego, agrega un archivo `compose.yaml`:

```yaml
# compose.yaml
services:
  php:
    image: dunglas/frankenphp
    restart: always
    ports:
      - "80:80" # HTTP
      - "443:443" # HTTPS
      - "443:443/udp" # HTTP/3
    volumes:
      - caddy_data:/data
      - caddy_config:/config

# Volúmenes necesarios para los certificados y configuración de Caddy
volumes:
  caddy_data:
  caddy_config:
```

> [!NOTE]
>
> Los ejemplos anteriores están destinados a uso en producción.
> En desarrollo, es posible que desees usar un volumen, una configuración PHP diferente y un valor diferente para la variable de entorno `SERVER_NAME`.
>
> Consulta el proyecto [Symfony Docker](https://github.com/dunglas/symfony-docker)
> (que usa FrankenPHP) para un ejemplo más avanzado usando imágenes multi-etapa,
> Composer, extensiones PHP adicionales, etc.

Finalmente, si usas Git, haz commit de estos archivos y haz push.

## Preparando un servidor

Para desplegar tu aplicación en producción, necesitas un servidor.
En este tutorial, usaremos una máquina virtual proporcionada por DigitalOcean, pero cualquier servidor Linux puede funcionar.
Si ya tienes un servidor Linux con Docker instalado, puedes saltar directamente a [Configurando un nombre de dominio](#configurando-un-nombre-de-dominio).

De lo contrario, usa [este enlace de afiliado de DigitalOcean](https://m.do.co/c/5d8aabe3ab80) para obtener $200 de crédito gratuito, crea una cuenta y luego haz clic en "Crear un Droplet".
Luego, haz clic en la pestaña "Marketplace" bajo la sección "Elegir una imagen" y busca la aplicación llamada "Docker".
Esto aprovisionará un servidor Ubuntu con las últimas versiones de Docker y Docker Compose ya instaladas.

Para fines de prueba, los planes más económicos serán suficientes.
Para un uso real en producción, probablemente querrás elegir un plan en la sección "uso general" que se adapte a tus necesidades.

![Desplegando FrankenPHP en DigitalOcean con Docker](../digitalocean-droplet.png)

Puedes mantener los valores predeterminados para otras configuraciones o ajustarlos según tus necesidades.
No olvides agregar tu clave SSH o crear una contraseña y luego presionar el botón "Finalizar y crear".

Luego, espera unos segundos mientras se aprovisiona tu Droplet.
Cuando tu Droplet esté listo, usa SSH para conectarte:

```console
ssh root@<droplet-ip>
```

## Configurando un nombre de dominio

En la mayoría de los casos, querrás asociar un nombre de dominio a tu sitio.
Si aún no tienes un nombre de dominio, deberás comprar uno a través de un registrador.

Luego, crea un registro DNS de tipo `A` para tu nombre de dominio que apunte a la dirección IP de tu servidor:

```dns
your-domain-name.example.com.  IN  A     207.154.233.113
```

Ejemplo con el servicio de Dominios de DigitalOcean ("Redes" > "Dominios"):

![Configurando DNS en DigitalOcean](../digitalocean-dns.png)

> [!NOTE]
>
> Let's Encrypt, el servicio utilizado por defecto por FrankenPHP para generar automáticamente un certificado TLS, no soporta el uso de direcciones IP puras. Usar un nombre de dominio es obligatorio para usar Let's Encrypt.

## Desplegar FrankenPHP con Docker Compose

Copia tu proyecto en el servidor usando `git clone`, `scp` o cualquier otra herramienta que se ajuste a tus necesidades.
Si usas GitHub, es posible que desees usar [una clave de despliegue](https://docs.github.com/en/free-pro-team@latest/developers/overview/managing-deploy-keys#deploy-keys).
Las claves de despliegue también son [soportadas por GitLab](https://docs.gitlab.com/ee/user/project/deploy_keys/).

Ejemplo con Git:

```console
git clone git@github.com:<username>/<project-name>.git
```

Ve al directorio que contiene tu proyecto (`<project-name>`) e inicia la aplicación en modo producción:

```console
docker compose up --wait
```

Tu servidor está en funcionamiento y se ha generado automáticamente un certificado HTTPS para ti.
Ve a `https://your-domain-name.example.com` y ¡disfruta!

> [!CAUTION]
>
> Docker puede tener una capa de caché, asegúrate de tener la compilación correcta para cada despliegue o vuelve a compilar tu proyecto con la opción `--no-cache` para evitar problemas de caché.

## Ejecutar detrás de un proxy inverso

Si FrankenPHP se ejecuta detrás de un proxy inverso o un balanceador de carga (por ejemplo, Nginx, AWS ELB, Google Cloud LB),
debes configurar la [opción global `trusted_proxies`](https://caddyserver.com/docs/caddyfile/options#trusted-proxies) en tu Caddyfile
para que Caddy confíe en los encabezados `X-Forwarded-*` entrantes:

```caddyfile
{
	servers {
		trusted_proxies static <your-IPs>
	}
}
```

Reemplaza `<your-IPs>` por los rangos de IP reales de tu proxy si es necesario.

Además, tu framework PHP también debe configurarse para confiar en el proxy.
Por ejemplo, establece la [variable de entorno `TRUSTED_PROXIES`](https://symfony.com/doc/current/deployment/proxies.html) para Symfony,
o el [middleware `trustedproxies`](https://laravel.com/docs/requests#configuring-trusted-proxies) para Laravel.

Sin ambas configuraciones, los encabezados como `X-Forwarded-For` y `X-Forwarded-Proto` se ignorarán,
lo que puede causar problemas como una detección incorrecta de HTTPS o direcciones IP de cliente erróneas.

## Despliegue en múltiples nodos

Si deseas desplegar tu aplicación en un clúster de máquinas, puedes usar [Docker Swarm](https://docs.docker.com/engine/swarm/stack-deploy/),
que es compatible con los archivos Compose proporcionados.
Para desplegar en Kubernetes, consulta [el gráfico Helm proporcionado con API Platform](https://api-platform.com/docs/deployment/kubernetes/), que usa FrankenPHP.

## Despliegue en macOS

FrankenPHP también se ejecuta de forma nativa en macOS.

Instálalo con [Homebrew](https://brew.sh):

```console
brew install dunglas/frankenphp/frankenphp
```

Para ejecutar FrankenPHP en segundo plano e iniciarlo automáticamente en el arranque, usa [`brew services`](https://github.com/Homebrew/homebrew-services):

```console
brew services start dunglas/frankenphp/frankenphp
```

El servicio ejecuta FrankenPHP con el archivo de configuración ubicado en `$(brew --prefix)/etc/Caddyfile`.

## Despliegue en Windows

FrankenPHP se ejecuta de forma nativa en Windows, con soporte completo para [el modo worker](worker.md) y [hot reloading](hot-reload.md).

Para instalarlo, ejecuta esto en PowerShell:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

Alternativamente, [descarga el archivo comprimido para Windows desde la página de versiones](https://github.com/php/frankenphp/releases).
Contiene el ejecutable de FrankenPHP así como el binario oficial de PHP para Windows.

Para ejecutar FrankenPHP en segundo plano e iniciarlo automáticamente en el arranque, regístralo como un servicio de Windows.
Como [recomienda la documentación de Caddy](https://caddyserver.com/docs/running#windows-service), usa [WinSW](https://github.com/winsw/winsw):

1. Descarga [la última versión de WinSW](https://github.com/winsw/winsw/releases) como `frankenphp-service.exe` en el directorio que contiene `frankenphp.exe`
2. En el mismo directorio, crea un archivo `frankenphp-service.xml`:

   ```xml
   <service>
     <id>frankenphp</id>
     <name>FrankenPHP</name>
     <description>The modern PHP app server (https://frankenphp.dev)</description>
     <executable>%BASE%\frankenphp.exe</executable>
     <arguments>run --config %BASE%\Caddyfile</arguments>
     <log mode="roll-by-time">
       <pattern>yyyy-MM-dd</pattern>
     </log>
   </service>
   ```

3. Instala e inicia el servicio:

   ```powershell
   .\frankenphp-service.exe install
   .\frankenphp-service.exe start
   ```

Los servicios de Windows no se pueden recargar. Para aplicar los cambios de configuración de manera controlada, sin reiniciar el servicio, ejecuta:

```powershell
.\frankenphp.exe reload --config Caddyfile
```

## Actualizaciones del binario autónomo

Para distribuir las correcciones de seguridad de PHP y de las bibliotecas sin esperar a una nueva versión de FrankenPHP, los binarios adjuntos a la última versión se reconstruyen cada día
(a medianoche UTC para Linux y macOS, a las 8 de la mañana UTC para Windows) y reemplazan a los anteriores con el mismo nombre.
Por lo tanto, sus sumas de verificación cambian de un día para otro. Los binarios adjuntos a versiones anteriores no se reconstruyen.

Para saber qué versión de PHP contiene un binario, ejecuta:

```console
frankenphp version
```

Cada binario está firmado con una [atestación de artefactos de GitHub](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations).
Para comprobar que un binario fue construido por la CI de FrankenPHP, sea cual sea el día en que se descargó, usa la [CLI de GitHub](https://cli.github.com):

```console
gh attestation verify frankenphp-linux-x86_64 --repo php/frankenphp
```

Si tus despliegues necesitan un binario reproducible byte a byte (por ejemplo, para fijar su suma de verificación), no lo descargues desde la página de versiones en el momento del despliegue.
En su lugar, guarda una copia verificada en tu propio repositorio de artefactos, o usa [las imágenes Docker](docker.md) fijadas por digest (`dunglas/frankenphp@sha256:...`).
