---
title: Logs do FrankenPHP com frankenphp_log() e Caddy
description: Emita logs estruturados a partir do PHP com frankenphp_log() ou error_log() no FrankenPHP, encaminhados pelo sistema de logging do Caddy como JSON para Datadog, Loki ou Elastic.
---

# Logs

> [!TIP]
> Os logs são uma parte da observabilidade do FrankenPHP. Consulte a página [Observabilidade](observability.md) para uma visão completa, incluindo monitoramento em tempo real e métricas.

O FrankenPHP se integra perfeitamente ao [sistema de logging do Caddy](https://caddyserver.com/docs/logging).
Você pode registrar mensagens usando funções PHP padrão ou aproveitar a função dedicada `frankenphp_log()` para recursos avançados
de logging estruturado.

## `frankenphp_log()`

A função `frankenphp_log()` permite emitir logs estruturados diretamente da sua aplicação PHP,
facilitando muito a ingestão em plataformas como Datadog, Grafana Loki ou Elastic, bem como o suporte ao OpenTelemetry.

Internamente, `frankenphp_log()` encapsula o [pacote `log/slog` do Go](https://pkg.go.dev/log/slog) para fornecer recursos avançados
de logging.

Esses logs incluem o nível de severidade e dados de contexto opcionais.

```php
function frankenphp_log(string $message, int $level = FRANKENPHP_LOG_LEVEL_INFO, array $context = []): void
```

### Parâmetros

- **`message`**: A string da mensagem de log.
- **`level`**: O nível de severidade do log. Pode ser qualquer número inteiro arbitrário. Constantes de conveniência são fornecidas para níveis comuns: `FRANKENPHP_LOG_LEVEL_DEBUG` (`-4`), `FRANKENPHP_LOG_LEVEL_INFO` (`0`), `FRANKENPHP_LOG_LEVEL_WARN` (`4`) e `FRANKENPHP_LOG_LEVEL_ERROR` (`8`). O padrão é `FRANKENPHP_LOG_LEVEL_INFO`.
- **`context`**: Um array associativo de dados adicionais a serem incluídos na entrada de log.

### Exemplo

```php
<?php

// Registra uma mensagem informativa simples
frankenphp_log("Hello from FrankenPHP!");

// Registra um aviso com dados de contexto
frankenphp_log(
    "Memory usage high",
    FRANKENPHP_LOG_LEVEL_WARN,
    [
        'current_usage' => memory_get_usage(),
        'peak_usage' => memory_get_peak_usage(),
    ],
);

```

Ao visualizar os logs (por exemplo, via `docker compose logs`), a saída aparecerá como JSON estruturado:

```json
{"level":"info","ts":1704067200,"logger":"frankenphp","msg":"Hello from FrankenPHP!"}
{"level":"warn","ts":1704067200,"logger":"frankenphp","msg":"Memory usage high","current_usage":10485760,"peak_usage":12582912}
```

`frankenphp_log()` também está disponível em `frankenphp php-cli`, onde escreve na saída de erro padrão.
`php-cli` não carrega o `Caddyfile`, portanto suas diretivas `log` não se aplicam ali.

## `error_log()`

O FrankenPHP também permite registrar logs usando a função padrão `error_log()`. Se o parâmetro `$message_type` for `4` (SAPI),
essas mensagens são encaminhadas ao logger do Caddy.

Por padrão, as mensagens enviadas via `error_log()` são tratadas como texto não estruturado.
Elas são úteis para compatibilidade com aplicações ou bibliotecas existentes que dependem da biblioteca padrão do PHP.

### Exemplo com error_log()

```php
error_log("Database connection failed", 4);
```

Isso aparecerá nos logs do Caddy, geralmente com um prefixo indicando que se originou do PHP.

> [!TIP]
> Para melhor observabilidade em ambientes de produção, prefira `frankenphp_log()`,
> pois ela permite filtrar logs por nível (Debug, Error, etc.)
> e consultar campos específicos na sua infraestrutura de logging.
