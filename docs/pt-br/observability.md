---
title: Observabilidade do FrankenPHP com métricas, logs e a TUI Ember
description: Monitore o FrankenPHP em desenvolvimento e produção usando métricas Prometheus, logs estruturados, o painel TUI Ember e configurações personalizadas de coleta com Grafana.
---

# Observabilidade

O FrankenPHP oferece recursos de observabilidade integrados: [métricas compatíveis com o Prometheus](metrics.md) e [logs estruturados](logging.md).
Esses recursos, combinados com as ferramentas recomendadas abaixo, oferecem visibilidade completa do comportamento da sua aplicação PHP em desenvolvimento e produção.

## TUI Ember e exportador Prometheus

O [Ember](https://github.com/alexandre-daubois/ember) é a maneira mais amigável de monitorar o FrankenPHP.

Ele se conecta à API de administração do Caddy e se integra profundamente ao FrankenPHP, fornecendo visibilidade em tempo real sem nenhuma configuração e sem infraestrutura externa.

Ele foi projetado para uso em desenvolvimento e produção, com um painel TUI para uso local e um modo daemon de exportação Prometheus para monitoramento em produção.

> [!TIP]
> Consulte a [documentação do Ember](https://github.com/alexandre-daubois/ember) para a lista completa de recursos e detalhes de configuração.

## Métricas

O FrankenPHP expõe métricas compatíveis com o Prometheus para threads, workers, processamento de requisições e profundidade da fila quando as [métricas do Caddy](https://caddyserver.com/docs/metrics) estão habilitadas.

Consulte a página [Métricas](metrics.md) para a lista completa de métricas disponíveis.

## Logs

O FrankenPHP se integra ao sistema de logging do Caddy e fornece `frankenphp_log()` para logs estruturados com níveis de severidade e dados de contexto, simplificando a ingestão em plataformas como Datadog, Grafana Loki ou Elastic.

Consulte a página [Logs](logging.md) para detalhes de uso.

## Configuração personalizada do Prometheus/Grafana

Se você preferir uma stack de monitoramento personalizada, pode coletar as métricas do FrankenPHP diretamente.
Há duas opções:

1. **Coletar diretamente do Caddy**: o Caddy expõe métricas em seu endpoint de administração (padrão: `localhost:2019/metrics`)
2. **Coletar via Ember**: ao executar o Ember com `--expose`, ele expõe as métricas do FrankenPHP junto com métricas calculadas a partir dos dados do Caddy (RPS, percentis de latência, taxas de erro) em um endpoint dedicado.
