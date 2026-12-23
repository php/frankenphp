---
title: Observabilidad de FrankenPHP con métricas, logs y la TUI Ember
description: Monitorea FrankenPHP en desarrollo y producción con métricas Prometheus, logs estructurados, el panel TUI Ember y configuraciones personalizadas de recolección con Grafana.
---

# Observabilidad

FrankenPHP proporciona funciones de observabilidad integradas: [métricas compatibles con Prometheus](metrics.md) y [registro de actividad estructurado](logging.md).
Estas funciones, combinadas con las herramientas recomendadas a continuación, te dan una visibilidad completa del comportamiento de tu aplicación PHP en desarrollo y producción.

## TUI y exportador Prometheus Ember

[Ember](https://github.com/alexandre-daubois/ember) es la forma más sencilla de monitorear FrankenPHP.

Se conecta a la API de administración de Caddy y se integra profundamente con FrankenPHP, proporcionando visibilidad en tiempo real sin configuración ni infraestructura externa.

Está diseñado para usarse en desarrollo y producción, con un panel TUI para uso local y un modo daemon de exportación a Prometheus para el monitoreo en producción.

> [!TIP]
> Consulta la [documentación de Ember](https://github.com/alexandre-daubois/ember) para ver la lista completa de funciones y los detalles de configuración.

## Métricas

FrankenPHP expone métricas compatibles con Prometheus sobre hilos, workers, procesamiento de solicitudes y profundidad de la cola cuando las [métricas de Caddy](https://caddyserver.com/docs/metrics) están habilitadas.

Consulta la página [Métricas](metrics.md) para ver la lista completa de métricas disponibles.

## Registro de actividad

FrankenPHP se integra con el sistema de registro de Caddy y proporciona `frankenphp_log()` para el registro estructurado con niveles de severidad y datos de contexto, lo que facilita la ingesta en plataformas como Datadog, Grafana Loki o Elastic.

Consulta la página [Registro de actividad](logging.md) para conocer los detalles de uso.

## Configuración personalizada de Prometheus/Grafana

Si prefieres una pila de monitoreo personalizada, puedes recolectar las métricas de FrankenPHP directamente.
Hay dos opciones:

1. **Recolectar directamente desde Caddy**: Caddy expone métricas en su endpoint de administración (por defecto: `localhost:2019/metrics`)
2. **Recolectar a través de Ember**: al ejecutar Ember con `--expose`, este expone las métricas de FrankenPHP junto con métricas calculadas a partir de los datos de Caddy (RPS, percentiles de latencia, tasas de error) en un endpoint dedicado.
