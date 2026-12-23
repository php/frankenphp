---
title: Usar FrankenPHP como biblioteca Go
description: Integra PHP en cualquier programa Go con la biblioteca FrankenPHP, sirve scripts PHP mediante net/http y limita los workers a instancias de servidor.
---

# Usar FrankenPHP como biblioteca Go

FrankenPHP no es solo un módulo de Caddy: puede integrarse como biblioteca en cualquier programa Go para ejecutar scripts PHP con `net/http`.

Los requisitos de compilación son los mismos que para [compilar FrankenPHP desde las fuentes](compile.md): un PHP compilado con la SAPI embed y ZTS habilitados, y los flags CGO correspondientes.

## Primeros pasos

Crea un `Server`, regístralo al inicializar FrankenPHP y úsalo como un `http.Handler`.

Para ver un ejemplo mínimo, consulta [https://pkg.go.dev](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP)

`NewServer()` recibe la raíz de documentos, seguida de opciones:

- `WithServerName()`: nombre legible que se usa para atribuir workers, métricas y logs al servidor (por defecto `server_<idx>` al registrarse)
- `WithServerSplitPath()`: sufijos de división de la ruta (por defecto `[".php"]`)
- `WithServerEnv()`: variables de entorno disponibles en cada solicitud
- `WithServerLogger()`: `*slog.Logger` que se usará (por defecto, el logger global)

`Init()` inicia el runtime de PHP y debe llamarse exactamente una vez antes de atender solicitudes; `Shutdown()` lo detiene. `Validate()` recibe las mismas opciones e indica si `Init()` las aceptaría, sin iniciar nada: un programa anfitrión que reemplaza una configuración en ejecución debe llamarla antes de detener la actual, ya que `Init()` solo informa de un error de declaración cuando el runtime anterior ya no existe. Llamar a `Server.ServeHTTP()` antes de `Init()` o después de `Shutdown()` devuelve `ErrNotRunning`. El mismo `*Server` puede volver a pasarse a `Init()` después de un `Shutdown()`, por ejemplo para recargar la configuración.

## Varios servidores

Pueden registrarse varios servidores a la vez, cada uno con su propia raíz de documentos, entorno y logger. Esto equivale a lo que hacen varios bloques `php_server` en un Caddyfile:

```go
// Registrar dos servidores con raíces de documentos separadas
api, _ := frankenphp.NewServer("api/public/")
admin, _ := frankenphp.NewServer("admin/public/")

err := frankenphp.Init(
	frankenphp.WithServer(api),
	frankenphp.WithServer(admin),
)
```

Las solicitudes atendidas mediante `api.ServeHTTP()` solo ven la configuración (y, como se explica a continuación, los workers) de ese servidor.

## Workers

Los [scripts de worker](worker.md) se declaran con `WithWorkers()`. Un worker puede limitarse a un servidor con `WithWorkerServerScope()`: solo las solicitudes manejadas por esa instancia de servidor llegarán al worker. Las solicitudes se asocian según la ruta del script, o mediante un matcher personalizado registrado con `WithWorkerMatcher()`:

```go
// Limitar los workers a un servidor
server, _ := frankenphp.NewServer("public/")

err := frankenphp.Init(
	frankenphp.WithServer(server),
	frankenphp.WithWorkers("app", "public/index.php", 4,
		frankenphp.WithWorkerServerScope(server),
	),
	frankenphp.WithWorkers("api", "public/api.php", 2,
		frankenphp.WithWorkerServerScope(server),
		frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/api/")
		}),
	),
)
```

Los workers declarados sin un servidor asociado son globales: se asocian por ruta de archivo en cualquier servidor. Como un worker global no tiene un conjunto de solicitudes con el que comparar, combinar `WithWorkerMatcher()` con un worker global es un error de configuración e `Init()` lo rechaza.

## Opciones por solicitud

`Server.ServeHTTP()` acepta valores `RequestOption` para sobrescribir la configuración del servidor en una sola solicitud, por ejemplo `WithRequestDocumentRoot()`, `WithRequestSplitPath()`, `WithRequestEnv()` o `WithRequestLogger()`.

## Compatibilidad con la API anterior a Server

La función de paquete `frankenphp.ServeHTTP()` sigue funcionando sin registrar ningún servidor: las solicitudes preparadas con `frankenphp.NewRequestWithContext()` se ejecutan en un servidor interno de respaldo que lleva la configuración global. El código nuevo debería preferir instancias explícitas de `Server`.
