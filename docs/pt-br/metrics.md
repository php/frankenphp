---
title: Métricas Prometheus do FrankenPHP para threads e workers
description: Lista de métricas compatíveis com o Prometheus expostas pelo FrankenPHP via Caddy, cobrindo threads PHP, workers, tempos de requisição, profundidade da fila, falhas e reinicializações.
---

# Métricas

> [!TIP]
> Para uma configuração completa de observabilidade, incluindo painéis em tempo real e monitoramento em produção, consulte a página [Observabilidade](observability.md).

## Exportação para o Prometheus

Quando as [métricas do Caddy](https://caddyserver.com/docs/metrics) estão habilitadas, o FrankenPHP expõe as seguintes métricas:

- `frankenphp_total_threads`: O número de threads PHP iniciadas, incluindo aquelas adicionadas pelo escalonamento automático.
- `frankenphp_busy_threads`: O número de threads PHP processando uma requisição no momento (workers em execução sempre consomem uma thread).
- `frankenphp_queue_depth`: O número de requisições regulares na fila.
- `frankenphp_total_workers{worker="[worker_name]"}`: O número total de workers.
- `frankenphp_busy_workers{worker="[worker_name]"}`: O número de workers processando uma requisição no momento.
- `frankenphp_worker_request_time{worker="[worker_name]"}`: O tempo gasto no processamento de requisições por todos os workers.
- `frankenphp_worker_request_count{worker="[worker_name]"}`: O número de requisições processadas por todos os workers.
- `frankenphp_ready_workers{worker="[worker_name]"}`: O número de workers que chamaram `frankenphp_handle_request` pelo menos uma vez.
- `frankenphp_worker_crashes{worker="[worker_name]"}`: O número de vezes que um worker foi encerrado inesperadamente.
- `frankenphp_worker_restarts{worker="[worker_name]"}`: O número de vezes que um worker foi reiniciado deliberadamente.
- `frankenphp_worker_queue_depth{worker="[worker_name]"}`: O número de requisições na fila.
- `frankenphp_opcache_restarts{reason="[reason]"}`: (experimental) O número de reinicializações agendadas da memória compartilhada do opcache, por motivo (`oom`, `hash`, `manual`). PHP 8.4 e superior.

Para métricas de worker, o placeholder `[worker_name]` é substituído pelo nome do worker no Caddyfile, caso contrário, o caminho absoluto do arquivo do worker será usado.

O opcache agenda uma reinicialização quando seu cache está cheio e mais de `opcache.max_wasted_percentage` dele foi desperdiçado por invalidações. A reinicialização é executada no início da próxima requisição; o cache fica desativado até lá, e threads PHP em execução ainda podem referenciar a memória antiga, o que pode travar o processo. O contador deve permanecer em zero: aumente `opcache.memory_consumption`, `opcache.max_accelerated_files` ou `opcache.max_wasted_percentage`. `manual` nunca deve aparecer, pois o FrankenPHP sobrescreve `opcache_reset()`. Cada reinicialização também é registrada nos logs. Esta métrica será removida quando o opcache lidar com reinicializações de forma segura em ZTS.

## Endpoint de estado das threads

O FrankenPHP expõe um endpoint `/frankenphp/threads` por meio da [API de administração do Caddy](https://caddyserver.com/docs/api).
Ele retorna um snapshot JSON de todas as threads PHP ativas, útil para depuração e para criar ferramentas de observabilidade.

```console
curl -s http://localhost:2019/frankenphp/threads | jq .
```

### Formato da resposta

O endpoint retorna um objeto JSON com a seguinte estrutura:

```json
{
    "ThreadDebugStates": [
        {
            "Index": 0,
            "Name": "worker-/path/to/worker.php",
            "State": "ready",
            "IsWaiting": true,
            "IsBusy": false,
            "WaitingSinceMilliseconds": 1234,
            "CurrentURI": "",
            "CurrentMethod": "",
            "RequestStartedAt": 0,
            "RequestCount": 42,
            "MemoryUsage": 2097152
        }
    ],
    "ReservedThreadCount": 3
}
```

### Campos

| Campo | Tipo | Descrição |
|---|---|---|
| `ReservedThreadCount` | integer | O número de threads reservadas para escalonamento automático que ainda não estão ativas. |

Cada entrada em `ThreadDebugStates` contém:

| Campo | Tipo | Descrição |
|---|---|---|
| `Index` | integer | O índice da thread. |
| `Name` | string | O nome da thread (por exemplo, o caminho do arquivo do worker). |
| `State` | string | O estado interno da thread (por exemplo, `ready`, `shutting down`). |
| `IsWaiting` | boolean | Se a thread está aguardando uma requisição. |
| `IsBusy` | boolean | Se a thread está processando uma requisição no momento. |
| `WaitingSinceMilliseconds` | integer | Há quanto tempo a thread está ociosa, em milissegundos. `0` se a thread estiver ocupada. |
| `CurrentURI` | string | A URI sendo processada no momento. Vazio se a thread estiver ociosa. |
| `CurrentMethod` | string | O método HTTP da requisição atual (por exemplo, `GET`, `POST`). Vazio se a thread estiver ociosa. |
| `RequestStartedAt` | integer | Timestamp Unix em milissegundos de quando a requisição atual começou. `0` se a thread estiver ociosa. |
| `RequestCount` | integer | O número total de requisições que esta thread processou desde que foi iniciada. |
| `MemoryUsage` | integer | O uso atual de memória PHP da thread, em bytes. |
