---
title: Guia de otimização de desempenho do FrankenPHP
description: Otimize o FrankenPHP para maior rendimento e menor latência: contagem de threads, modo worker, glibc vs musl, runtime do Go, OPcache e opções do Caddyfile.
---

# Desempenho

Por padrão, o FrankenPHP tenta oferecer um bom equilíbrio entre desempenho e facilidade de uso.
No entanto, é possível melhorar substancialmente o desempenho usando uma configuração apropriada.

## Ajustando threads e workers do FrankenPHP

Por padrão, o FrankenPHP inicia 2 vezes mais threads e workers (no modo worker) do que o número de núcleos de CPU disponíveis.

Os valores apropriados dependem muito de como sua aplicação foi escrita, do que ela faz e do seu hardware.
Recomendamos fortemente alterar esses valores. Para a melhor estabilidade do sistema, é recomendável manter `max_threads` x `memory_limit` < `available_memory`, já que `max_threads` limita cada thread que o processo executa.

Para encontrar os valores corretos, é melhor executar testes de carga simulando tráfego real.
[k6](https://k6.io) e [Gatling](https://gatling.io) são boas ferramentas para isso.

Para configurar o número de threads, use a opção `num_threads` da diretiva global `frankenphp`.

Para alterar o número de workers, use a opção `num` da seção `worker` da diretiva `frankenphp`.

`num_threads` conta as threads que atendem às requisições que nenhum worker atende, e as threads que um worker inicia vêm além disso, portanto, dar a um worker mais threads nunca tira capacidade do resto do site. `max_threads` limita todo o processo, workers incluídos, que é o que a heurística de memória de `auto` limita. O log de inicialização relata o total disso como `total_threads` e `worker_threads`.

### `max_threads`

Embora seja sempre melhor saber exatamente como será o seu tráfego, aplicações reais tendem a ser mais imprevisíveis.
O [configuração](config.md#caddyfile-config) `max_threads` permite que o FrankenPHP crie threads adicionais automaticamente em tempo de execução até o limite especificado.
`max_threads` pode ajudar você a descobrir quantas threads são necessárias para lidar com seu tráfego e pode tornar o servidor mais resiliente a picos de latência.
Se definido como `auto`, o limite será estimado dividindo a memória disponível pelo `memory_limit` no seu `php.ini`.
A memória disponível é a do sistema, limitada pela memória máxima do runtime do Go: `frankenphp run` e `frankenphp php-server`
definem isso como 90% da memória limite do contêiner, ou da memória do sistema se não houver um (`AUTOMEMLIMIT` altera essa proporção),
e `GOMEMLIMIT` define isso explicitamente. Se não for possível fazer isso, por exemplo, fora do Linux sem `GOMEMLIMIT`,
`auto` usará como padrão o dobro das threads iniciadas na inicialização. Lembre-se de que `auto` pode subestimar fortemente o número de threads necessárias.
`max_threads` é semelhante ao [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children) do PHP-FPM. A principal diferença é que o FrankenPHP usa threads em vez de processos e as delega automaticamente entre diferentes scripts worker e o 'modo clássico' conforme necessário.

## Modo worker para maior rendimento

Habilitar [o modo worker do FrankenPHP](worker.md) melhora drasticamente o desempenho,
mas sua aplicação deve ser adaptada para ser compatível com este modo:
você precisa criar um script worker e garantir que a aplicação não esteja vazando memória.

## Evite musl em produção: prefira builds com glibc

A variante Alpine Linux das imagens oficiais do Docker e os binários padrão que fornecemos usam [a biblioteca C musl](https://musl.libc.org).

O PHP é conhecido por ser [mais lento](<https://gitlab.alpinelinux.org/alpine/>
