---
title: Executando Symfony com FrankenPHP (Docker, modo worker, recarregamento instantâneo)
description: Como executar uma aplicação Symfony com FrankenPHP usando o Symfony Docker, uma instalação local, o modo worker, o recarregamento instantâneo, o AssetMapper e o X-Sendfile.
---

# Symfony

## Executando Symfony com o Symfony Docker

Para projetos [Symfony](https://symfony.com), recomendamos usar o [Symfony Docker](https://github.com/dunglas/symfony-docker), a configuração Docker oficial do Symfony mantida pelo autor do FrankenPHP. Ele fornece um ambiente completo baseado em Docker com FrankenPHP, HTTPS automático, HTTP/2, HTTP/3 e suporte ao modo worker prontos para uso.

## Instalando Symfony com FrankenPHP localmente

Como alternativa, você pode executar seus projetos Symfony com FrankenPHP a partir da sua máquina local:

1. [Instale o FrankenPHP](../#começando)
2. Adicione a seguinte configuração a um arquivo chamado `Caddyfile` no diretório raiz do seu projeto Symfony:

   ```caddyfile
   # Caddyfile
   # O nome de domínio do seu servidor
   localhost

   root public/
   php_server {
   	# Evita a busca por arquivos de índice de diretório, o Symfony roteia tudo por index.php
   	try_files {path} index.php
   	# Opcional: habilita o modo worker para melhor desempenho
   	worker ./public/index.php
   }
   ```

   Consulte a [documentação de desempenho](performance.md) para mais otimizações.

3. Inicie o FrankenPHP a partir do diretório raiz do seu projeto Symfony: `frankenphp run`

## Modo worker do Symfony com FrankenPHP

Desde o Symfony 7.4, o modo worker do FrankenPHP é suportado nativamente.

Para versões mais antigas, instale o pacote FrankenPHP do [PHP Runtime](https://github.com/php-runtime/runtime):

```console
composer require runtime/frankenphp-symfony
```

Inicie seu servidor de aplicação definindo a variável de ambiente `APP_RUNTIME` para usar o Symfony Runtime do FrankenPHP:

```console
docker run \
    -e FRANKENPHP_CONFIG="worker ./public/index.php" \
    -e APP_RUNTIME=Runtime\\FrankenPhpSymfony\\Runtime \
    -v $PWD:/app \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

Saiba mais sobre [o modo worker](worker.md).

### Auditando a compatibilidade com o modo worker

O [Igor PHP](https://github.com/igor-php/igor-php) é um linter estático que analisa projetos Symfony em busca de vazamentos de estado antes que eles causem problemas em produção: serviços sem `ResetInterface`, propriedades com estado que não são redefinidas, variáveis estáticas locais mutáveis, chamadas a `exit()`/`die()` e escritas em superglobais. Ele audita o código da sua aplicação, bem como os serviços declarados em `vendor/`.

```console
composer require --dev igor-php/igor-php
vendor/bin/igor-php .
```

## Recarregamento instantâneo para Symfony

O recarregamento instantâneo é habilitado por padrão no [Symfony Docker](https://github.com/dunglas/symfony-docker).

Para usar o recurso de [recarregamento instantâneo](hot-reload.md) sem o Symfony Docker, habilite o [Mercure](mercure.md) e adicione a subdiretiva `hot_reload` à diretiva `php_server` no seu `Caddyfile`:

```caddyfile
localhost

mercure {
	anonymous
}

root public/
php_server {
	hot_reload
	worker ./public/index.php
}
```

Em seguida, adicione o seguinte código ao seu arquivo `templates/base.html.twig`:

```twig
{# templates/base.html.twig #}
{% if app.request.server.has('FRANKENPHP_HOT_RELOAD') %}
    <meta name="frankenphp-hot-reload:url" content="{{ app.request.server.get('FRANKENPHP_HOT_RELOAD') }}">
    <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
    <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
{% endif %}
```

Por fim, execute `frankenphp run` a partir do diretório raiz do seu projeto Symfony.

## Pré-comprimindo assets

O [componente AssetMapper](https://symfony.com/doc/current/frontend/asset_mapper.html) do Symfony pode pré-comprimir assets com Brotli e Zstandard durante a implantação. O FrankenPHP (por meio do `file_server` do Caddy) pode servir esses arquivos pré-comprimidos diretamente, evitando a sobrecarga da compressão em tempo real.

1. Compile e comprima seus assets:

   ```console
   php bin/console asset-map:compile
   ```

2. Atualize seu `Caddyfile` para servir os assets pré-comprimidos:

   ```caddyfile
   # Caddyfile
   localhost

   root public/

   handle /assets/* {
   	file_server {
   		precompressed zstd br gzip
   	}
   }

   php_server {
   	worker ./public/index.php
   }
   ```

A diretiva `precompressed` instrui o Caddy a procurar versões pré-comprimidas do arquivo requisitado (por exemplo, `app.css.zst`, `app.css.br`) e servi-las diretamente se o cliente for compatível.

## Servindo arquivos estáticos grandes (`X-Sendfile`)

O FrankenPHP permite [servir arquivos estáticos grandes com eficiência](x-sendfile.md) após executar código PHP (para controle de acesso, estatísticas, etc.).

O Symfony HttpFoundation [suporta nativamente este recurso](https://symfony.com/doc/current/components/http_foundation.html#serving-files).
Após [configurar seu `Caddyfile`](x-sendfile.md#configurando-x-accel-redirect-no-caddyfile-do-frankenphp), ele determinará automaticamente o valor correto para o cabeçalho `X-Accel-Redirect` e o adicionará à resposta:

```php
use Symfony\Component\HttpFoundation\BinaryFileResponse;

BinaryFileResponse::trustXSendfileTypeHeader();
$response = new BinaryFileResponse(__DIR__.'/../private-files/file.txt');

// ...
```

## Aplicações Symfony como binários independentes

Usando o [recurso de incorporação de aplicações do FrankenPHP](embed.md), é possível distribuir aplicações Symfony
como binários independentes.

Siga estes passos para preparar e empacotar sua aplicação Symfony:

1. Prepare sua aplicação:

   ```console
   # Exporta o projeto para se livrar de .git/, etc.
   mkdir $TMPDIR/my-prepared-app
   git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
   cd $TMPDIR/my-prepared-app

   # Define as variáveis de ambiente adequadas
   echo APP_ENV=prod > .env.local
   echo APP_DEBUG=0 >> .env.local

   # Remove os testes e outros arquivos desnecessários para economizar espaço
   # Como alternativa, adicione esses arquivos com o atributo export-ignore no seu arquivo .gitattributes
   rm -Rf tests/

   # Instala as dependências
   composer install --ignore-platform-reqs --no-dev -a

   # Otimiza o arquivo .env
   composer dump-env prod
   ```

2. Crie um arquivo chamado `static-build.Dockerfile` no repositório da sua aplicação:

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # Se você pretende executar o binário em sistemas musl-libc, use o static-builder-musl

   # Copia sua aplicação
   WORKDIR /go/src/app/dist/app
   COPY . .

   # Compila o binário estático
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > Alguns arquivos `.dockerignore` (por exemplo, o [`.dockerignore` padrão do Symfony Docker](https://github.com/dunglas/symfony-docker/blob/main/.dockerignore))
   > ignorarão o diretório `vendor/` e os arquivos `.env`. Certifique-se de ajustar ou remover o arquivo `.dockerignore` antes da compilação.

3. Construa:

   ```console
   docker build -t static-symfony-app -f static-build.Dockerfile .
   ```

4. Extraia o binário:

   ```console
   docker cp $(docker create --name static-symfony-app-tmp static-symfony-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-symfony-app-tmp
   ```

5. Inicie o servidor:

   ```console
   ./my-app php-server
   ```

Saiba mais sobre as opções disponíveis e como compilar binários para outros sistemas operacionais na documentação de [incorporação de aplicações](embed.md).
