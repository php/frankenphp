---
title: Problemas conhecidos, extensões incompatíveis e soluções alternativas do FrankenPHP
description: Referência das limitações do FrankenPHP, incluindo extensões PHP não suportadas, ressalvas da musl libc, configuração TLS do Docker com 127.0.0.1 e scripts @php do Composer.
---

# Known issues

## Unsupported PHP extensions

The following extensions are known not to be compatible with FrankenPHP:

| Name                                                     | Reason                                                                                  | Alternatives                                                                                                                                                                    |
| -------------------------------------------------------- | --------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [imap](https://www.php.net/manual/imap.installation.php) | Not thread-safe                                                                         | [javanile/php-imap2](https://github.com/javanile/php-imap2), [webklex/php-imap](https://github.com/Webklex/php-imap), [ImapEngine](https://github.com/DirectoryTree/ImapEngine) |
| [pcov](https://github.com/krakjoe/pcov)                  | Not thread-safe ([SIGSEGV in classic mode](https://github.com/krakjoe/pcov/issues/132)) | Collect coverage with the CLI SAPI (run PHPUnit/Pest outside FrankenPHP)                                                                                                        |

## Buggy PHP extensions

The following extensions have known bugs and unexpected behaviors when used with FrankenPHP:

| Name                                                                                                  | Problem                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ----------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [blackfire](https://docs.blackfire.io/php/integrations/frankenphp#support)                            | Worker file watching (`watch`) and hot reload (`hot_reload`) are unsupported.                                                                                                                                                                                                                                                                                                                                                           |
| [imagick](https://github.com/Imagick/imagick)                                                         | ImageMagick's OpenMP threads conflict with FrankenPHP's threads, causing instability and crashes. Mitigate by disabling ImageMagick threading via `\Imagick::setResourceLimit(\Imagick::RESOURCETYPE_THREAD, 1)` or by compiling ImageMagick with `--disable-openmp`. OpenMP is already disabled in the static binaries and the official `apt`/`apk`/`rpm` packages, so only the Docker images and Homebrew installations are affected. |
| [newrelic](https://docs.newrelic.com/docs/apm/agents/php-agent/getting-started/php-agent-compatibility-requirements/) | Requires the FrankenPHP beta version. The [FrankenPHP beta](https://github.com/newrelic/newrelic-php-agent/tree/frankenphp-beta-1) supports ZTS in classic and worker modes. [Request beta access](https://github.com/newrelic/newrelic-php-agent/issues/864#issuecomment-4906998302).                                                                                                                                                  |

## Exceder o limite de memória "hard" do PHP paralisa o servidor inteiro

Desde o PHP 8.2.35, 8.3.36, 8.4.27 e 8.5.12, exceder o `memory_limit` não para mais o script imediatamente: o erro fatal "Allowed memory size exhausted" é lançado na próxima chamada de função ou iteração de loop.
Se o script alocar além do limite de memória "hard" antes disso, o PHP encerra o processo.
O limite "hard" padrão é o dobro do `memory_limit` (ou `memory_limit` mais 1 GiB acima de 1 GiB) e pode ser alterado com a configuração INI `memory_hard_limit_percent`.

O código que continua executando além do `memory_limit` pode atingir esse limite, por exemplo, uma única alocação maior que `memory_limit` (como `array_merge()` em grandes arrays) ou concatenações de strings consecutivas.

O PHP-FPM perde apenas um processo filho.
O FrankenPHP atende a todas as requisições a partir de threads de um único processo, então cada requisição em andamento é perdida e o servidor para até ser reiniciado.
Execute o FrankenPHP sob um supervisor que o reinicie, como uma política de reinício do Docker ou o `Restart=` do systemd (já configurado nos pacotes `deb` e `rpm`).

## get_browser

A função [get_browser()](https://www.php.net/manual/function.get-browser.php) parece apresentar mau desempenho após algum tempo. Uma solução alternativa é armazenar em cache (por exemplo, com [APCu](https://www.php.net/manual/book.apcu.php)) os resultados por user agent, pois são estáticos.

## Standalone binary and Alpine-based Docker images

The fully static binary and Alpine-based Docker images (`dunglas/frankenphp:*-alpine`) use [musl libc](https://musl.libc.org/) instead of [glibc and friends](https://www.etalabs.net/compare_libcs.html), to keep a smaller binary size.
This may lead to some compatibility issues.
In particular, the glob flag `GLOB_BRACE` is [not available](https://www.php.net/manual/function.glob.php).

Prefer using the GNU variant of the static binary and Debian-based Docker images if you encounter issues.

## Document root on a FAT file system

On Linux, FAT file systems (`vfat` and `msdos`) ignore trailing dots in file names: a request for `/config.php.` opens `config.php`, and the file server sends its source code instead of running it.

Store the document root on another file system, such as ext4 or XFS. If you can't, reject these paths before `php_server` in your `Caddyfile`:

```caddyfile
example.com {
	root /mnt/app/public

	@trailingDots path_regexp (?i)\.php\.+(/|$)
	respond @trailingDots 404

	php_server
}
```

If `split` is set to other extensions, add them to the pattern. The `php-server` command has no equivalent option: use a `Caddyfile` instead.

## Usando `https://127.0.0.1` com Docker

Por padrão, o FrankenPHP gera um certificado TLS para `localhost`.
É a opção mais fácil e recomendada para desenvolvimento local.

Se você realmente deseja usar `127.0.0.1` como host, é possível configurá-lo para gerar um certificado para ele definindo o nome do servidor como `127.0.0.1`.

Infelizmente, isso não é suficiente ao usar o Docker devido ao [seu sistema de rede](https://docs.docker.com/network/).
Você receberá um erro TLS semelhante a `curl: (35) LibreSSL/3.3.6: error:1404B438:SSL routines:ST_CONNECT:tlsv1 alert internal error`.

Se você estiver usando Linux, uma solução é usar [o driver de rede do host](https://docs.docker.com/network/network-tutorial-host/):

```console
docker run \
    -e SERVER_NAME="127.0.0.1" \
    -v $PWD:/app/public \
    --network host \
    dunglas/frankenphp
```

O driver de rede do host não é compatível com Mac e Windows. Nessas plataformas, você terá que adivinhar o endereço IP do contêiner e incluí-lo nos nomes dos servidores.

Execute o `docker network inspect bridge` e olhe para a chave `Containers` para identificar o último endereço IP atualmente atribuído sob a chave `IPv4Address`, e incremente-o por um. Se nenhum contêiner estiver em execução, o primeiro endereço IP atribuído é geralmente `172.17.0.2`.

Em seguida, inclua isso na variável de ambiente `SERVER_NAME`:

```console
docker run \
    -e SERVER_NAME="127.0.0.1, 172.17.0.3" \
    -v $PWD:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

> [!CAUTION]
>
> Certifique-se de substituir `172.17.0.3` pelo IP que será atribuído ao seu contêiner.

Agora você deve conseguir acessar `https://127.0.0.1` a partir da máquina host.

Se este não for o caso, inicie o FrankenPHP em modo de depuração para tentar descobrir o problema:

```console
docker run \
    -e CADDY_GLOBAL_OPTIONS="debug" \
    -e SERVER_NAME="127.0.0.1" \
    -v $PWD:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Scripts do Composer que referenciam `@php`

[Scripts do Composer](https://getcomposer.org/doc/articles/scripts.md) podem querer executar um binário PHP para algumas tarefas, por exemplo, em [um projeto Laravel](laravel.md) para executar `@php artisan package:discover --ansi`. Isso [atualmente falha](https://github.com/php/frankenphp/issues/483#issuecomment-1899890915) por dois motivos:

- O Composer não sabe como chamar o binário do FrankenPHP;
- O Composer pode adicionar configurações do PHP usando a flag `-d` no comando, que o FrankenPHP ainda não suporta.

Como solução alternativa, podemos criar um script de shell em `/usr/local/bin/php` que remove os parâmetros não suportados e, em seguida, chama o FrankenPHP:

```bash
#!/usr/bin/env bash
# /usr/local/bin/php
args=("$@")
index=0
for i in "$@"
do
    if [ "$i" == "-d" ]; then
        unset 'args[$index]'
        unset 'args[$index+1]'
    fi
    index=$((index+1))
done

/usr/local/bin/frankenphp php-cli "${args[@]}"
```

Em seguida, defina a variável de ambiente `PHP_BINARY` para o caminho do nosso script `php` e execute o Composer:

```console
export PHP_BINARY=/usr/local/bin/php
composer install
```

## Solução de problemas de TLS/SSL com binários estáticos

Ao usar os binários estáticos, você pode encontrar os seguintes erros relacionados a TLS, por exemplo, ao enviar e-mails usando STARTTLS:

```text
Unable to connect with STARTTLS: stream_socket_enable_crypto(): SSL operation failed with code 5. OpenSSL Error messages:
error:80000002:system library::No such file or directory
error:80000002:system library::No such file or directory
error:80000002:system library::No such file or directory
error:0A000086:SSL routines::certificate verify failed
```

Como o binário estático não empacota certificados TLS, você precisa apontar o OpenSSL para a instalação local de certificados de CA.

Inspecione a saída de [`openssl_get_cert_locations()`](https://www.php.net/manual/function.openssl-get-cert-locations.php),
para descobrir onde os certificados de CA devem ser instalados e armazene-os neste local.

> [!WARNING]
>
> Contextos web e CLI podem ter configurações diferentes.
> Certifique-se de executar `openssl_get_cert_locations()` no contexto apropriado.

[Certificados CA extraídos do Mozilla podem ser baixados no site do cURL](https://curl.se/docs/caextract.html).

Como alternativa, muitas distribuições, incluindo Debian, Ubuntu e Alpine, fornecem pacotes chamados `ca-certificates` que contêm esses certificados.

Também é possível usar o `SSL_CERT_FILE` e o `SSL_CERT_DIR` para indicar ao OpenSSL onde procurar por certificados CA:

```console
# Define variáveis de ambiente para certificados TLS
export SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
export SSL_CERT_DIR=/etc/ssl/certs
```
