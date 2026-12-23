---
title: Ejecutar Yii3 con FrankenPHP (Docker, modo worker)
description: Cómo ejecutar una aplicación Yii3 con FrankenPHP usando la imagen Docker, una instalación local o el modo worker con el paquete yii-runner-frankenphp.
---

# Yii3

## Ejecutar Yii3 con la imagen Docker de FrankenPHP

Servir una aplicación web [Yii](https://www.yiiframework.com/) con FrankenPHP es tan fácil como montar el proyecto en el directorio `/app` de la imagen Docker oficial.

Ejecuta este comando desde el directorio principal de tu aplicación Yii:

```console
docker run -p 80:80 -p 443:443 -p 443:443/udp -v $PWD:/app dunglas/frankenphp
```

¡Y listo!

## Instalar Yii3 con FrankenPHP localmente

Alternativamente, puedes ejecutar tus proyectos Yii con FrankenPHP desde tu máquina local:

1. [Descarga el binario correspondiente a tu sistema](../#binario-autónomo)
2. Añade la siguiente configuración a un archivo llamado `Caddyfile` en el directorio raíz de tu proyecto Yii:

   ```caddyfile
   {
   	frankenphp
   }

   # El nombre de dominio de tu servidor
   localhost {
   	# Habilitar compresión (opcional)
   	encode zstd br gzip
   	# Ejecutar archivos PHP desde el directorio public/ y servir activos
   	php_server {
   		root public/
   		try_files {path} index.php
   	}
   }
   ```

3. Inicia FrankenPHP desde el directorio raíz de tu proyecto Yii: `frankenphp run`

## Modo worker de Yii3

Para ejecutar tu aplicación Yii en [modo worker](worker.md), instala el [runner de Yii para FrankenPHP](https://github.com/yiisoft/yii-runner-frankenphp):

```console
composer require yiisoft/yii-runner-frankenphp
```

Luego, crea un archivo llamado `worker.php` en el directorio raíz de tu aplicación:

```php
<?php

declare(strict_types=1);

use Yiisoft\Yii\Runner\FrankenPHP\FrankenPHPApplicationRunner;

require_once __DIR__ . '/vendor/autoload.php';

(new FrankenPHPApplicationRunner(rootPath: __DIR__))->run();
```

Actualiza tu `Caddyfile` para iniciar la aplicación en modo worker:

```caddyfile
{
	frankenphp
}

localhost {
	encode zstd br gzip
	php_server {
		root public/
		worker ./worker.php {
			# Enviar todas las solicitudes al worker
			match *
			# Recargar los workers cuando cambien los archivos PHP (solo en desarrollo)
			watch ./**/*.php
		}
	}
}
```

Si tu aplicación se basa en la [plantilla oficial de aplicación Yii](https://github.com/yiisoft/app), consulta el [readme del paquete](https://github.com/yiisoft/yii-runner-frankenphp) para ver un ejemplo completo de `worker.php` con configuración de depuración, entorno y manejador de errores.

Para limitar el número de solicitudes que un worker maneja antes de ser reiniciado (útil para mitigar fugas de memoria), establece la variable de entorno `MAX_REQUESTS`. Por defecto, los workers manejan solicitudes indefinidamente.

Al usar el modo worker, asegúrate de que los servicios con estado se reinicien después de cada solicitud. Consulta la [documentación del modo worker](worker.md) y la [documentación de `StateResetter` de Yii DI](https://github.com/yiisoft/di#resetting-services-state) para más detalles.
