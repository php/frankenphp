# Contribuindo

Para uma visão geral da arquitetura do FrankenPHP (tipos de threads, máquina de
estados, limite CGO, fluxo de requisições), consulte a
[documentação sobre o funcionamento interno](internals.md).

## Compilando o PHP

### Com Docker (Linux)

Crie a imagem Docker de desenvolvimento:

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

A imagem contém as ferramentas de desenvolvimento usuais (Go, GDB,
Valgrind...) e usa os seguintes locais de configuração do PHP:

- php.ini: `/etc/frankenphp/php.ini`.
  Um arquivo `php.ini` com configurações de desenvolvimento é fornecido por
  padrão.
- Arquivos de configuração adicionais: `/etc/frankenphp/php.d/*.ini`.
- Extensões PHP: `/usr/lib/frankenphp/modules/`.

Se a sua versão do Docker for anterior à 23.0, a compilação falhará devido ao
[problema de padrão do `.dockerignore`](https://github.com/moby/moby/pull/42676).
Adicione diretórios ao `.dockerignore`:

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### Sem Docker (Linux e macOS)

[Siga as instruções para compilar a partir do código-fonte](compile.md) e passe
a flag de configuração `--debug`.

## Executando a suíte de testes

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Módulo Caddy

Construa o Caddy com o módulo Caddy FrankenPHP:

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

Execute o Caddy com o módulo Caddy FrankenPHP:

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

O servidor está escutando em `127.0.0.1:80`:

> [!NOTE]
> Se você estiver usando o Docker, terá que vincular a porta 80 do contêiner ou
> executar de dentro do contêiner.

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## Servidor de teste mínimo

Construa o servidor de teste mínimo:

```console
cd internal/testserver/
go build
cd ../../
```

Execute o servidor de teste:

```console
cd testdata/
../internal/testserver/testserver
```

O servidor está escutando em `127.0.0.1:8080`:

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Desenvolvimento no Windows

1. Configure o Git para sempre usar finais de linha `lf`:

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. Instale o Visual Studio, o Git e o Go:

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. Instale o vcpkg:

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [Baixe a versão mais recente da biblioteca watcher para Windows](https://github.com/e-dant/watcher/releases) e extraia-a em um diretório chamado `C:\watcher`.
5. [Baixe a versão **Thread Safe** mais recente do PHP e do SDK do PHP para Windows](https://windows.php.net/download/) e extraia-os em diretórios chamados `C:\php` e `C:\php-devel`.
6. Clone o repositório Git do FrankenPHP:

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. Instale as dependências:

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. Configure as variáveis de ambiente necessárias (PowerShell):

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. Execute os testes:

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. Compile o binário:

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## Construindo imagens Docker localmente

Imprima o plano do bake:

```console
docker buildx bake -f docker-bake.hcl --print
```

Construa imagens FrankenPHP para amd64 localmente:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

Construa imagens FrankenPHP para arm64 localmente:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

Construa imagens FrankenPHP do zero para arm64 e amd64 e envie para o Docker
Hub:

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## Depurando falhas de segmentação com compilações estáticas

1. Baixe a versão de depuração do binário do FrankenPHP do GitHub ou crie sua
   própria compilação estática personalizada, incluindo símbolos de depuração:

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. Substitua sua versão atual do `frankenphp` pelo executável de depuração do
   FrankenPHP.
3. Inicie o FrankenPHP normalmente (alternativamente, você pode iniciar o
   FrankenPHP diretamente com o GDB: `gdb --args frankenphp run`).
4. Anexe ao processo com o GDB:

   ```console
   gdb -p `pidof frankenphp`
   ```

5. Se necessário, digite `continue` no shell do GDB.
6. Faça o FrankenPHP travar.
7. Digite `bt` no shell do GDB.
8. Copie a saída.

## Depurando falhas de segmentação no GitHub Actions

1. Abra o arquivo `.github/workflows/tests.yml`.
2. Habilite os símbolos de depuração do PHP:

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. Habilite o `tmate` para se conectar ao contêiner:

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. Conecte-se ao contêiner.
5. Abra o `frankenphp.go`.
6. Habilite o `cgosymbolizer`:

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. Baixe o módulo: `go get`.
8. No contêiner, você pode usar o GDB e similares:

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. Quando a falha for corrigida, reverta todas essas alterações.

## Configuração do ambiente de desenvolvimento (WSL/Unix)

### Configuração inicial

Siga as instruções em [compilando a partir do código-fonte](compile.md).
Os passos pressupõem o seguinte ambiente:

- Go instalado em `/usr/local/go`
- Código-fonte do PHP clonado em `~/php-src`
- PHP compilado em: `/usr/local/bin/php`
- Código-fonte do FrankenPHP clonado em `~/frankenphp`

### Configuração do CLion para desenvolver o código de ligação CGO e o código-fonte do PHP

1. Instale o CLion (no seu sistema operacional host)

   - Baixe em [JetBrains](https://www.jetbrains.com/clion/download/)
   - Inicie (se estiver no Windows, no WSL):

     ```bash
     clion &>/dev/null
     ```

2. Abra o projeto no CLion

   - Abra o CLion → Open → Selecione o diretório `~/frankenphp`
   - Adicione uma cadeia de build: Settings → Build, Execution, Deployment → Custom Build Targets
   - Selecione qualquer Build Target e, em `Build`, configure uma External Tool (chame-a, por exemplo, de go build)
   - Configure um script wrapper que compile o frankenphp para você, chamado `go_compile_frankenphp.sh`

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - Em Program, selecione `go_compile_frankenphp.sh`
   - Deixe Arguments em branco
   - Working Directory: `~/frankenphp/caddy/frankenphp`

3. Configure os Run Targets

   - Vá em Run → Edit Configurations
   - Crie:
     - frankenphp:
       - Tipo: Native Application
       - Target: selecione o target `go build` que você criou
       - Executável: `~/frankenphp/caddy/frankenphp/frankenphp`
       - Argumentos: os argumentos com os quais você quer iniciar o frankenphp, por exemplo, `php-cli test.php`

4. Depure arquivos Go a partir do CLion

   - Clique com o botão direito em um arquivo \*.go na visualização Project à esquerda
   - Override file type → C/C++

   Agora você pode colocar pontos de interrupção em arquivos C, C++ e Go.
   Para obter realce de sintaxe para os imports do php-src, pode ser necessário informar ao CLion os caminhos de inclusão. Crie um
   arquivo `compile_flags.txt` em `~/frankenphp` com o seguinte conteúdo:

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### Configuração do GoLand para o desenvolvimento do FrankenPHP

Use o GoLand para o desenvolvimento principal em Go, mas o depurador não consegue depurar código C.

1. Instale o GoLand (no seu sistema operacional host)

   - Baixe em [JetBrains](https://www.jetbrains.com/go/download/)

     ```bash
     goland &>/dev/null
     ```

2. Abra no GoLand

   - Inicie o GoLand → Open → Selecione o diretório `~/frankenphp`

---

### Configuração do Go

- Selecione Go Build
  - Nome: `frankenphp`
  - Run kind: Directory
- Diretório: `~/frankenphp/caddy/frankenphp`
- Diretório de saída: `~/frankenphp/caddy/frankenphp`
- Diretório de trabalho: `~/frankenphp/caddy/frankenphp`
- Ambiente (ajuste conforme a saída do seu $(php-config ...)):
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Argumentos da ferramenta Go: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Argumentos do programa: por exemplo, `php-cli -i`

Para depurar arquivos C a partir do GoLand:

- Clique com o botão direito em um arquivo \*.c na visualização Project à esquerda
- Override file type → Go

Agora você pode colocar pontos de interrupção em arquivos C, C++ e Go.

---

### Configuração do GoLand no Windows

1. Siga a [seção Desenvolvimento no Windows](#desenvolvimento-no-windows)

2. Instale o GoLand

   - Baixe em [JetBrains](https://www.jetbrains.com/go/download/)
   - Inicie o GoLand

3. Abra no GoLand

   - Selecione **Open** → Escolha o diretório onde você clonou o `frankenphp`

4. Configure o Go Build

   - Vá em **Run** → **Edit Configurations**
   - Clique em **+** e selecione **Go Build**
   - Nome: `frankenphp`
   - Run kind: **Directory**
   - Diretório: `.\caddy\frankenphp`
   - Diretório de saída: `.\caddy\frankenphp`
   - Diretório de trabalho: `.\caddy\frankenphp`
   - Argumentos da ferramenta Go: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Variáveis de ambiente: veja a [seção Desenvolvimento no Windows](#desenvolvimento-no-windows)
   - Argumentos do programa: por exemplo, `php-server`

---

### Notas sobre depuração e integração

- Use o CLion para depurar o funcionamento interno do PHP e o código de ligação `cgo`
- Use o GoLand para o desenvolvimento principal e a depuração em Go
- O FrankenPHP pode ser adicionado como uma configuração de execução no CLion para depuração unificada de C/Go, se necessário, mas o realce de sintaxe não funcionará em arquivos Go

## Recursos diversos de desenvolvimento

- [PHP embedding in uWSGI](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [PHP embedding in NGINX Unit](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [PHP embedding in Go (go-php)](https://github.com/deuill/go-php)
- [PHP embedding in Go (GoEmPHP)](https://github.com/mikespook/goemphp)
- [PHP embedding in C++](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [Extending and Embedding PHP, por Sara Golemon](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [What the heck is TSRMLS_CC, anyway?](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [SDL bindings](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Recursos relacionados ao Docker

- [Definição do arquivo Bake](https://docs.docker.com/build/customize/bake/file-definition/)
- [`docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## Comando útil

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## Traduzindo a documentação

Para traduzir a documentação e o site para um novo idioma, siga estes passos:

1. Crie um novo diretório com o código ISO de 2 caracteres do idioma no
   diretório `docs/` deste repositório.
2. Copie todos os arquivos `.md` da raiz do diretório `docs/` para o novo
   diretório (sempre use a versão em inglês como fonte para tradução, pois está
   sempre atualizada).
3. Copie os arquivos `README.md` e `CONTRIBUTING.md` do diretório raiz para o
   novo diretório.
4. Traduza o conteúdo dos arquivos, mas não altere os nomes dos arquivos, nem
   traduza strings que comecem com `> [!` (é uma marcação especial para o
   GitHub).
5. Crie um pull request com as traduções.
6. No
   [repositório do site](https://github.com/dunglas/frankenphp-website/tree/main),
   copie e traduza os arquivos de tradução nos diretórios `content/`, `data/` e
   `i18n/`.
7. Traduza os valores no arquivo YAML criado.
8. Abra um pull request no repositório do site.
