---
title: Guia de otimização de desempenho do FrankenPHP
description: "Otimize o FrankenPHP para maior rendimento e menor latência: contagem de threads, modo worker, glibc vs musl, runtime do Go, OPcache, JIT e opções do Caddyfile."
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
A [configuração](config.md#configuração-do-caddyfile) `max_threads` permite que o FrankenPHP crie threads adicionais automaticamente em tempo de execução até o limite especificado.
`max_threads` pode ajudar você a descobrir quantas threads são necessárias para lidar com seu tráfego e pode tornar o servidor mais resiliente a picos de latência.
Se definido como `auto`, o limite será estimado dividindo a memória disponível pelo `memory_limit` no seu `php.ini`.
A memória disponível é a do sistema, limitada pelo limite de memória do runtime do Go: `frankenphp run` e `frankenphp php-server`
o definem como 90% do limite de memória do contêiner, ou da memória do sistema se não houver um limite (`AUTOMEMLIMIT` altera essa proporção),
e `GOMEMLIMIT` o define explicitamente. Se não for possível fazer isso, por exemplo, fora do Linux sem `GOMEMLIMIT`,
`auto` usará como padrão o dobro das threads iniciadas na inicialização. Lembre-se de que `auto` pode subestimar fortemente o número de threads necessárias.
`max_threads` é semelhante ao [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children) do PHP-FPM. A principal diferença é que o FrankenPHP usa threads em vez de processos e as delega automaticamente entre diferentes scripts worker e o 'modo clássico' conforme necessário.

## Modo worker para maior rendimento

Habilitar [o modo worker do FrankenPHP](worker.md) melhora drasticamente o desempenho,
mas sua aplicação deve ser adaptada para ser compatível com este modo:
você precisa criar um script worker e garantir que a aplicação não esteja vazando memória.

## Evite musl em produção: prefira builds com glibc

A variante Alpine Linux das imagens oficiais do Docker e os binários padrão que fornecemos usam [a biblioteca C musl](https://musl.libc.org).

O PHP é conhecido por ser [mais lento](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381) ao usar esta biblioteca C alternativa em vez da biblioteca GNU tradicional,
especialmente quando compilado no modo ZTS (thread-safe), necessário para o FrankenPHP. A diferença pode ser significativa em um ambiente com muitas threads.

Além disso, [alguns bugs só acontecem ao usar musl](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl).

Em ambientes de produção, recomendamos o uso do FrankenPHP vinculado à glibc, compilado com um nível de otimização apropriado.

Isso pode ser feito usando as imagens Docker do Debian, usando [os pacotes .deb, .rpm ou .apk dos nossos mantenedores](https://pkgs.henderkes.com), ou [compilando o FrankenPHP a partir do código-fonte](compile.md).

Para contêineres mais leves ou seguros, você pode considerar [uma imagem Debian reforçada](docker.md#endurecendo-imagens) em vez de Alpine.

## Configuração do runtime do Go para o FrankenPHP

O FrankenPHP é escrito em Go.

Em geral, o runtime do Go não requer nenhuma configuração especial, mas em certas circunstâncias,
configurações específicas melhoram o desempenho.

Você provavelmente deseja definir a variável de ambiente `GODEBUG` como `cgocheck=0` (o padrão nas imagens Docker do FrankenPHP).

Se você executa o FrankenPHP em contêineres (Docker, Kubernetes, LXC...) e limita a memória disponível para os contêineres,
defina a variável de ambiente `GOMEMLIMIT` para a quantidade de memória disponível.

Para mais detalhes, [leia a referência das variáveis de ambiente do runtime do Go](https://pkg.go.dev/runtime#hdr-Environment_Variables) para aproveitar ao máximo o runtime.

## `file_server`

Por padrão, a diretiva `php_server` configura automaticamente um servidor de arquivos para
servir arquivos estáticos (assets) armazenados no diretório raiz.

Este recurso é conveniente, mas tem um custo.
Para desativá-lo, use a seguinte configuração:

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

Além de arquivos estáticos e arquivos PHP, `php_server` também tentará servir o arquivo de índice da sua aplicação
e os arquivos de índice de diretório (`/path/` -> `/path/index.php`). Se você não precisa de arquivos de índice de diretório,
pode desativá-los definindo explicitamente `try_files` assim:

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # adicionar explicitamente o root aqui permite um melhor cache
}
```

Isso pode reduzir significativamente o número de operações desnecessárias com arquivos (cerca de 6% menos tempo de CPU por requisição para uma aplicação Symfony no modo worker).
Um equivalente no modo worker da configuração anterior seria:

```caddyfile
route {
    php_server { # use "php" em vez de "php_server" se você não precisar do servidor de arquivos
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # envia todas as requisições diretamente para o worker
        }
    }
}
```

Uma abordagem alternativa com 0 operações desnecessárias no sistema de arquivos seria usar a diretiva `php` e separar
os arquivos estáticos do PHP por caminho. Essa abordagem funciona bem se toda a sua aplicação for servida por um único arquivo de entrada.
Um exemplo de [configuração](config.md#configuração-do-caddyfile) que serve arquivos estáticos atrás de uma pasta `/assets` poderia ser assim:

```caddyfile
# Caddyfile: separa os assets estáticos das requisições PHP para evitar buscas no sistema de arquivos
route {
    @assets {
        path /assets/*
    }

    # tudo o que está em /assets é gerenciado pelo servidor de arquivos
    file_server @assets {
        root /root/to/your/app
    }

    # tudo o que não está em /assets é gerenciado pelo seu arquivo de índice ou worker PHP
    rewrite index.php
    php {
        root /root/to/your/app # adicionar explicitamente o root aqui permite um melhor cache
    }
}
```

## Evite placeholders do Caddyfile em caminhos críticos

Você pode usar [placeholders](https://caddyserver.com/docs/conventions#placeholders) nas diretivas `root` e `env`.
No entanto, isso impede o armazenamento em cache desses valores e acarreta um custo significativo de desempenho.

Se possível, evite placeholders nessas diretivas.

## `resolve_root_symlink`

Por padrão, se o diretório raiz for um link simbólico, ele será resolvido automaticamente pelo FrankenPHP (isso é necessário para o funcionamento correto do PHP).
Se o diretório raiz não for um link simbólico, você pode desativar esse recurso.

```caddyfile
php_server {
    resolve_root_symlink false
}
```

Isso melhorará o desempenho se a diretiva `root` contiver [placeholders](https://caddyserver.com/docs/conventions#placeholders).
O ganho será insignificante em outros casos.

## Desempenho dos logs do FrankenPHP

O logging é obviamente muito útil, mas, por definição,
requer operações de E/S e alocações de memória, o que reduz consideravelmente o desempenho.
Certifique-se de [definir o nível de logging](https://caddyserver.com/docs/caddyfile/options#log) corretamente
e registrar em log apenas o necessário.

## Otimização de desempenho do PHP para o FrankenPHP

O FrankenPHP usa o interpretador PHP oficial.
Todas as otimizações de desempenho usuais relacionadas ao PHP se aplicam ao FrankenPHP.

Em particular:

- verifique se o [OPcache](https://www.php.net/manual/book.opcache.php) está instalado, habilitado e configurado corretamente
- habilite as [otimizações do carregador automático do Composer](https://getcomposer.org/doc/articles/autoloader-optimization.md)
- certifique-se de que o cache do `realpath` seja grande o suficiente para as necessidades da sua aplicação
- use [pré-carregamento](https://www.php.net/manual/opcache.preloading.php)

Para mais detalhes, leia [a documentação do Symfony sobre otimização de desempenho](https://symfony.com/doc/current/performance.html)
(a maioria das dicas é útil mesmo se você não usa o Symfony).

### OPcache

Os limites padrão do OPcache são dimensionados para aplicações pequenas.
Para uma aplicação baseada em framework em produção, aumente-os:

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.memory_consumption 256
			opcache.interned_strings_buffer 64
			opcache.max_accelerated_files 32531
			opcache.validate_timestamps 0
		}
	}
}
```

Com `opcache.validate_timestamps` definido como `0`, o PHP nunca verifica se os scripts foram alterados:
reinicie o processo do FrankenPHP após cada implantação, pois recarregar a configuração ou reiniciar os workers mantém os scripts em cache.

### JIT

O PHP vem com seu [compilador JIT](https://www.php.net/manual/opcache.configuration.php#ini.opcache.jit) desativado.
Habilitar o JIT de rastreamento (tracing) acelera a maioria das aplicações, especialmente no modo worker:

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.jit tracing
		}
	}
}
```

Medido no Linux com PHP 8.6, em tempo de CPU por requisição:

| Aplicação | Modo clássico | Modo worker          |
| --------- | ------------- | -------------------- |
| Symfony   | -5%           | -10% a -15%          |
| Laravel   | -6%           | -7% a -13% (Octane)  |

O JIT armazena o código compilado em um buffer de 64 MB por padrão (`opcache.jit_buffer_size`).
Se `opcache_get_status()['jit']['buffer_free']` cair para `0`, o JIT para de compilar código novo: aumente o tamanho do buffer.

Se você tiver travamentos com o JIT, desative-o com `opcache.jit disable` e [reporte o bug](https://github.com/php/php-src/issues).

## Use nomes canônicos de cabeçalhos HTTP

O FrankenPHP armazena os cabeçalhos de resposta na forma canônica do Go:
a primeira letra e cada letra após um hífen são maiúsculas, as demais são minúsculas (`Content-Type`, `X-Request-Id`).
Quando um nome de cabeçalho definido com `header()`, ou por meio de um framework, como `$response->headers->set()` do Symfony, está em minúsculas,
o Go aloca uma cópia canônica dele para cada resposta.

```php
header('x-request-id: '.$id); // copiado para "X-Request-Id" a cada resposta
header('X-Request-Id: '.$id); // usado como está
```

Cada nome em minúsculas custa cerca de 15 ns e uma pequena alocação por resposta.
O ganho é pequeno, mas gratuito: os nomes de cabeçalhos não diferenciam maiúsculas de minúsculas, e o Apache e o NGINX com PHP-FPM tratam ambas as grafias da mesma forma.

Mantenha a grafia usual dos nomes que contêm siglas, como `ETag` e `WWW-Authenticate`.

## Dividindo o pool de threads do FrankenPHP para endpoints lentos

É comum que aplicações interajam com serviços externos lentos, como uma
API que tende a ser instável sob alta carga ou que consistentemente leva mais de 10 segundos para responder.
Nesses casos, pode ser benéfico dividir o pool de threads para ter pools "lentos" dedicados.
Isso impede que os endpoints lentos consumam todos os recursos/threads do servidor e
limita a concorrência de requisições direcionadas ao endpoint lento, semelhante a um
pool de conexões.

```caddyfile
# Caddyfile: pool de threads dedicado do FrankenPHP para endpoints lentos
example.com {
    php_server {
        root /app/public # a raiz da sua aplicação
        worker index.php {
            match /slow-endpoint/* # todas as requisições com caminho /slow-endpoint/* são tratadas por este pool de threads
            num 1 # mínimo de 1 thread para requisições que correspondem a /slow-endpoint/*
            max_threads 20 # permite até 20 threads para requisições que correspondem a /slow-endpoint/*, se necessário
        }
        worker index.php {
            match * # todas as outras requisições são tratadas separadamente
            num 1 # mínimo de 1 thread para outras requisições, mesmo que os endpoints lentos comecem a travar
            max_threads 20 # permite até 20 threads para outras requisições, se necessário
        }
    }
}
```

Geralmente, também é aconselhável lidar com endpoints muito lentos de forma assíncrona, usando mecanismos relevantes como filas de mensagens.
