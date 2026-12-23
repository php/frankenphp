---
title: Use o FrankenPHP como uma biblioteca Go
description: Incorpore o PHP em qualquer programa Go com a biblioteca FrankenPHP, sirva scripts PHP por meio do net/http e associe workers a instâncias de servidor.
---

# Use o FrankenPHP como uma biblioteca Go

O FrankenPHP não é apenas um módulo Caddy: ele pode ser incorporado como uma biblioteca em qualquer programa Go para executar scripts PHP com `net/http`.

Os requisitos de compilação são os mesmos que para [compilar o FrankenPHP a partir do código-fonte](compile.md): um PHP compilado com a SAPI embed e ZTS habilitado, e as flags CGO correspondentes.

## Começando

Crie um `Server`, registre-o ao inicializar o FrankenPHP e use-o como um `http.Handler`.

Para um exemplo mínimo, consulte [https://pkg.go.dev](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP)

`NewServer()` recebe o document root, seguido de opções:

- `WithServerName()`: nome legível usado para atribuir workers, métricas e logs ao servidor (o padrão é `server_<idx>` no registro)
- `WithServerSplitPath()`: sufixos de divisão de caminho (o padrão é `[".php"]`)
- `WithServerEnv()`: variáveis de ambiente disponibilizadas para cada requisição
- `WithServerLogger()`: `*slog.Logger` a ser usado (o padrão é o logger global)

`Init()` inicia o runtime do PHP e deve ser chamada exatamente uma vez antes de servir requisições; `Shutdown()` o encerra. `Validate()` recebe as mesmas opções e informa se `Init()` as aceitaria, sem iniciar nada: um host que substitui uma configuração em execução deve chamá-la antes de encerrar a atual, pois `Init()` só reporta um erro de declaração depois que o runtime anterior deixou de existir. Chamar `Server.ServeHTTP()` antes de `Init()` ou depois de `Shutdown()` retorna `ErrNotRunning`. O mesmo `*Server` pode ser passado novamente para `Init()` após um `Shutdown()`, por exemplo, para recarregar a configuração.

## Múltiplos servidores

Vários servidores podem ser registrados ao mesmo tempo, cada um com seu próprio document root, ambiente e logger. Isso equivale ao que múltiplos blocos `php_server` fazem em um Caddyfile:

```go
// Registrando dois servidores com document roots separados
api, _ := frankenphp.NewServer("api/public/")
admin, _ := frankenphp.NewServer("admin/public/")

err := frankenphp.Init(
	frankenphp.WithServer(api),
	frankenphp.WithServer(admin),
)
```

As requisições servidas por meio de `api.ServeHTTP()` veem apenas a configuração (e, veja abaixo, os workers) desse servidor.

## Workers

[Scripts de worker](worker.md) são declarados com `WithWorkers()`. Um worker pode ter seu escopo limitado a um servidor com `WithWorkerServerScope()`: apenas as requisições tratadas por essa instância de servidor chegarão ao worker. As requisições são correspondidas pelo caminho do script ou por um matcher personalizado registrado com `WithWorkerMatcher()`:

```go
// Limitando o escopo dos workers a um servidor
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

Workers declarados sem escopo de servidor são globais: eles correspondem pelo caminho do arquivo em qualquer servidor. Como um worker global não tem um conjunto de requisições ao qual corresponder, combinar `WithWorkerMatcher()` com um worker global é um erro de configuração, e `Init()` o rejeita.

## Opções por requisição

`Server.ServeHTTP()` aceita `RequestOption`s para sobrescrever a configuração do servidor para uma única requisição, por exemplo, `WithRequestDocumentRoot()`, `WithRequestSplitPath()`, `WithRequestEnv()` ou `WithRequestLogger()`.

## Compatibilidade com a API anterior ao Server

A função `frankenphp.ServeHTTP()`, no nível do pacote, continua funcionando sem registrar nenhum servidor: as requisições preparadas com `frankenphp.NewRequestWithContext()` são executadas em um servidor interno de fallback que carrega a configuração global. Código novo deve preferir instâncias explícitas de `Server`.
