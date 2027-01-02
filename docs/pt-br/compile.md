---
title: Compilar o FrankenPHP a partir do código-fonte com libphp.so
description: Construa o FrankenPHP a partir do código-fonte no Linux, macOS, FreeBSD e Windows, vinculando o PHP como uma biblioteca compartilhada via xcaddy ou go build, e adicione módulos Caddy e extensões personalizadas.
---

# Compilar a partir do código-fonte

Este documento explica como criar um binário FrankenPHP que carregará o PHP como uma biblioteca compartilhada.
Este é o método recomendado.

Como alternativa, [compilações totalmente e principalmente estáticas](static.md) também podem ser criadas.

> [!NOTE]
>
> Para compilar o FrankenPHP no Windows, siga [a seção de Desenvolvimento no Windows da documentação de contribuição](https://frankenphp.dev/docs/contributing/#windows-development).

## Instalar o PHP

O FrankenPHP é compatível com PHP 8.2 e superior.

Apenas as [versões do PHP suportadas pelo projeto PHP](https://www.php.net/supported-versions.php) são suportadas, e apenas sua versão de correção mais recente: o PHP envia correções de bugs e de segurança em novas versões de correção.

### Com o Homebrew (Linux e Mac)

A maneira mais fácil de instalar uma versão do libphp compatível com o FrankenPHP é usar os pacotes ZTS fornecidos pelo [Homebrew PHP](https://github.com/shivammathur/homebrew-php).

Primeiro, se ainda não o fez, instale o [Homebrew](https://brew.sh).

Em seguida, instale a variante ZTS do PHP, Brotli (opcional, para suporte à compressão) e watcher (opcional, para detecção de alterações de arquivos):

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### Compilando o PHP

Alternativamente, você pode compilar o PHP a partir do código-fonte com as opções necessárias para o FrankenPHP seguindo estes passos.

Primeiro, [obtenha o código-fonte do PHP](https://www.php.net/downloads.php) e extraia-o:

```console
tar xf php-*
cd php-*/
```

Em seguida, execute o script `configure` com as opções necessárias para a sua plataforma.
As seguintes flags `./configure` são obrigatórias, mas você pode adicionar outras, por exemplo, para compilar extensões ou recursos adicionais.

#### Linux e FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

Use o gerenciador de pacotes [Homebrew](https://brew.sh/) para instalar as dependências necessárias e opcionais:

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

Em seguida, execute o script configure:

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### Compilar o PHP

Finalmente, compile e instale o PHP:

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## Instalar dependências opcionais

Alguns recursos do FrankenPHP dependem de dependências opcionais do sistema que devem ser instaladas.
Alternativamente, esses recursos podem ser desativados passando tags de compilação para o compilador Go.

| Recurso                        | Dependência                                                                                                   | Tag de compilação para desativá-lo |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------ | ----------------------- |
| Compressão Brotli             | [Brotli](https://github.com/google/brotli)                                                                   | nobrotli                |
| Reiniciar workers na alteração de arquivos | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                        | nowatcher               |
| [Mercure](mercure.md)          | [Biblioteca Go do Mercure](https://pkg.go.dev/github.com/dunglas/mercure) (instalada automaticamente, licenciada sob AGPL) | nomercure               |

## Compilar o aplicativo Go

Agora você pode construir o binário final.

### Usando o xcaddy

A maneira recomendada é usar o [xcaddy](https://github.com/caddyserver/xcaddy) para compilar o FrankenPHP.
O `xcaddy` também facilita a adição de [módulos Caddy personalizados](https://caddyserver.com/docs/modules/) e extensões do FrankenPHP:

```console
CGO_ENABLED=1 \
XCADDY_GO_BUILD_FLAGS="-ldflags='-w -s' -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim" \
CGO_CFLAGS=$(php-config --includes) \
CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" \
xcaddy build \
    --output frankenphp \
    --with github.com/dunglas/frankenphp/caddy \
    --with github.com/dunglas/mercure/caddy \
    --with github.com/dunglas/vulcain/caddy \
    --with github.com/dunglas/caddy-cbrotli
    # Adicione módulos Caddy extras e extensões do FrankenPHP aqui
    # opcionalmente, se você quiser compilar a partir do seu código-fonte do frankenphp:
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

Para compilar sem o Brotli, adicione `nobrotli` a `XCADDY_GO_BUILD_FLAGS` e remova
`--with github.com/dunglas/caddy-cbrotli` do comando acima.
A tag de compilação desativa o suporte ao Brotli do FrankenPHP, mas não remove módulos do Caddy incluídos explicitamente.
Manter o módulo `caddy-cbrotli` ainda exige a biblioteca Brotli, mesmo com `nobrotli`.

> [!TIP]
>
> Se você estiver usando musl libc (o padrão no Alpine Linux) e Symfony,
> pode ser necessário aumentar o tamanho padrão da pilha.
> Caso contrário, você poderá receber erros como `PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression`
>
> Para fazer isso, altere a variável de ambiente `XCADDY_GO_BUILD_FLAGS` para algo como
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> (altere o valor do tamanho da pilha de acordo com as necessidades do seu aplicativo).

### Sem o xcaddy

Alternativamente, é possível compilar o FrankenPHP sem o `xcaddy` usando o comando `go` diretamente:

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

Para compilar sem o Brotli, adicione `nobrotli` à lista de `-tags` acima.
Isso também exclui o módulo Caddy do Brotli importado pelo comando empacotado, de modo que a biblioteca Brotli não é necessária.
