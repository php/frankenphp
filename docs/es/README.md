# FrankenPHP: servidor de aplicaciones moderno para PHP

<h1 align="center"><a href="https://frankenphp.dev"><img src="../../frankenphp.png" alt="FrankenPHP" width="600"></a></h1>

FrankenPHP es un servidor de aplicaciones moderno para PHP construido sobre el servidor web [Caddy](https://caddyserver.com/).

FrankenPHP otorga superpoderes a tus aplicaciones PHP gracias a sus características de vanguardia: [_Early Hints_](early-hints.md), [modo worker](worker.md), [funcionalidades en tiempo real](mercure.md), [hot reloading](hot-reload.md), HTTPS automático, soporte para HTTP/2 y HTTP/3...

FrankenPHP funciona con cualquier aplicación PHP y hace que tus proyectos Laravel y Symfony sean más rápidos que nunca gracias a sus integraciones oficiales con el modo worker.

FrankenPHP también puede usarse como una biblioteca Go autónoma que permite integrar PHP en cualquier aplicación usando `net/http`.

[**Más información** en _frankenphp.dev_](https://frankenphp.dev) y en esta presentación:

<a href="https://dunglas.dev/2022/10/frankenphp-the-modern-php-app-server-written-in-go/"><img src="https://dunglas.dev/wp-content/uploads/2022/10/frankenphp.png" alt="Diapositivas" width="600"></a>

## Para comenzar

### Script de instalación

En Linux y macOS, copia esta línea en tu terminal para instalar automáticamente
una versión adaptada a tu plataforma:

```console
curl https://frankenphp.dev/install.sh | sh
```

En Windows, ejecuta esto en PowerShell:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

### Binario autónomo

Proporcionamos binarios de FrankenPHP para Linux, macOS (Apple Silicon) y Windows
que contienen [PHP 8.5](https://www.php.net/releases/8.5/).

Los binarios de Linux están enlazados estáticamente, por lo que pueden usarse en cualquier distribución de Linux sin instalar ninguna dependencia. Los binarios de macOS también son autocontenidos.
Contienen la mayoría de las extensiones PHP populares.
Los archivos comprimidos para Windows contienen el binario oficial de PHP para Windows.

[Descargar FrankenPHP](https://github.com/php/frankenphp/releases)

Los binarios de la última versión se reconstruyen a diario para incluir las correcciones de seguridad de PHP. Consulta [cómo verificarlos y fijarlos](production.md#actualizaciones-del-binario-autónomo).

### Paquetes rpm

Nuestros mantenedores proponen paquetes rpm para todos los sistemas que usan `dnf`. Para instalar, ejecuta:

```console
sudo dnf install https://rpm.henderkes.com/static-php-1-0.noarch.rpm
sudo dnf module enable php-zts:static-8.5 # 8.2-8.5 disponibles
sudo dnf install frankenphp
```

**Instalación de extensiones:** `sudo dnf install php-zts-<extension>`

Para extensiones no disponibles por defecto, usa [PIE](https://github.com/php/pie):

```console
sudo dnf install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Paquetes deb

Nuestros mantenedores proponen paquetes deb para todos los sistemas que usan `apt`. Para instalar, ejecuta:

```console
VERSION=85 # 82-85 disponibles
sudo curl https://pkg.henderkes.com/api/packages/${VERSION}/debian/repository.key -o /etc/apt/keyrings/static-php${VERSION}.asc
echo "deb [signed-by=/etc/apt/keyrings/static-php${VERSION}.asc] https://pkg.henderkes.com/api/packages/${VERSION}/debian php-zts main" | sudo tee -a /etc/apt/sources.list.d/static-php${VERSION}.list
sudo apt update
sudo apt install frankenphp
```

**Instalación de extensiones:** `sudo apt install php-zts-<extension>`

Para extensiones no disponibles por defecto, usa [PIE](https://github.com/php/pie):

```console
sudo apt install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Paquetes apk

Nuestros mantenedores proponen paquetes apk para todos los sistemas que usan `apk`. Para instalar, ejecuta:

```console
VERSION=85 # 82-85 disponibles
echo "https://pkg.henderkes.com/api/packages/${VERSION}/alpine/main/php-zts" | sudo tee -a /etc/apk/repositories
KEYFILE=$(curl -sJOw '%{filename_effective}' https://pkg.henderkes.com/api/packages/${VERSION}/alpine/key)
sudo mv ${KEYFILE} /etc/apk/keys/ &&
sudo apk update &&
sudo apk add frankenphp
```

**Instalación de extensiones:** `sudo apk add php-zts-<extension>`

Para extensiones no disponibles por defecto, usa [PIE](https://github.com/php/pie):

```console
sudo apk add pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Homebrew

FrankenPHP también está disponible como paquete [Homebrew](https://brew.sh) para macOS y Linux.

```console
brew install dunglas/frankenphp/frankenphp
```

**Instalación de extensiones:** Usa [PIE](https://github.com/php/pie).

### Uso

Para servir el contenido del directorio actual, ejecuta:

```console
frankenphp php-server
```

También puedes ejecutar scripts en línea de comandos con:

```console
frankenphp php-cli /path/to/your/script.php
```

Para los paquetes deb y rpm, también puedes iniciar el servicio systemd:

```console
sudo systemctl start frankenphp
```

### Docker

Las [imágenes Docker](docker.md) también están disponibles:

```console
docker run -v .:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Ve a `https://localhost`, ¡listo!

> [!TIP]
>
> No intentes usar `https://127.0.0.1`. Usa `https://localhost` y acepta el certificado auto-firmado.
> Usa [la variable de entorno `SERVER_NAME`](config.md#variables-de-entorno) para cambiar el dominio a usar.

## Documentación

- [El modo clásico](classic.md)
- [El modo worker](worker.md)
- [Migrar desde Nginx/PHP-FPM](migrate.md)
- [Soporte para Early Hints (código de estado HTTP 103)](early-hints.md)
- [Tiempo real](mercure.md)
- [Registro de actividad](logging.md)
- [Hot reloading](hot-reload.md)
- [Servir eficientemente archivos estáticos grandes](x-sendfile.md)
- [Configuración](config.md)
- [Escribir extensiones PHP en Go](extensions.md)
- [Imágenes Docker](docker.md)
- [Despliegue en producción](production.md)
- [Optimización del rendimiento](performance.md)
- [Crear aplicaciones PHP **autónomas**, auto-ejecutables](embed.md)
- [Crear una compilación estática](static.md)
- [Compilar desde las fuentes](compile.md)
- [Observabilidad](observability.md)
- [Integración con WordPress](wordpress.md)
- [Integración con Symfony](symfony.md)
- [Integración con Laravel](laravel.md)
- [Integración con Yii3](yii3.md)
- [Problemas conocidos](known-issues.md)
- [Aplicación de demostración (Symfony) y benchmarks](https://github.com/dunglas/frankenphp-demo)
- [Usar como biblioteca Go](library.md)
- [Documentación de la biblioteca Go](https://pkg.go.dev/github.com/dunglas/frankenphp)
- [Contribuir y depurar](CONTRIBUTING.md)
- [Funcionamiento interno (visión general de la arquitectura)](internals.md)

## Ejemplos y esqueletos

- [Symfony](symfony.md)
- [API Platform](https://api-platform.com/docs/symfony)
- [Laravel](laravel.md)
- [Yii3](yii3.md)
- [Sulu](https://sulu.io/blog/running-sulu-with-frankenphp)
- [WordPress](https://github.com/StephenMiracle/frankenwp)
- [Drupal](https://github.com/dunglas/frankenphp-drupal)
- [Joomla](https://github.com/alexandreelise/frankenphp-joomla)
- [TYPO3](https://github.com/ochorocho/franken-typo3)
- [Magento2](https://github.com/ekino/frankenphp-magento2)
- [WoltLab Suite](https://github.com/SoftCreatRMedia/frankenphp-woltlab-suite)
