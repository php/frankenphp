# Contribuer

Pour une vue d'ensemble de l'architecture de FrankenPHP (types de threads, machine à états, frontière CGO, flux des requêtes), consultez la [documentation sur le fonctionnement interne](internals.md).

## Compiler PHP

### Avec Docker (Linux)

Construisez l'image Docker de développement :

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

L'image contient les outils de développement habituels (Go, GDB, Valgrind...) et utilise les emplacements de configuration PHP suivants

- php.ini : `/etc/frankenphp/php.ini` Un fichier php.ini avec des préréglages de développement est fourni par défaut.
- fichiers de configuration supplémentaires : `/etc/frankenphp/php.d/*.ini`
- extensions php : `/usr/lib/frankenphp/modules/`

Si votre version de Docker est inférieure à 23.0, la construction échouera à cause d'un [problème de pattern](https://github.com/moby/moby/pull/42676) dans `.dockerignore`. Ajoutez les répertoires à `.dockerignore`.

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### Sans Docker (Linux et macOS)

[Suivez les instructions pour compiler à partir des sources](compile.md) et passez l'indicateur de configuration `--debug`.

## Exécution de la suite de tests

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Module Caddy

Construire Caddy avec le module FrankenPHP :

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

Exécuter Caddy avec le module FrankenPHP :

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

Le serveur est configuré pour écouter à l'adresse `127.0.0.1:80` :

> [!NOTE]
>
> Si vous utilisez Docker, vous devrez soit lier le port 80 du conteneur, soit exécuter depuis l'intérieur du conteneur.

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## Serveur de test minimal

Construire le serveur de test minimal :

```console
cd internal/testserver/
go build
cd ../../
```

Lancer le serveur de test :

```console
cd testdata/
../internal/testserver/testserver
```

Le serveur est configuré pour écouter à l'adresse `127.0.0.1:8080` :

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Développement sous Windows

1. Configurez Git pour toujours utiliser les fins de ligne `lf`

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. Installez Visual Studio, Git et Go :

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. Installez vcpkg :

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [Téléchargez la dernière version de la bibliothèque watcher pour Windows](https://github.com/e-dant/watcher/releases) et extrayez-la dans un répertoire nommé `C:\watcher`
5. [Téléchargez la dernière version **Thread Safe** de PHP et du SDK PHP pour Windows](https://windows.php.net/download/), et extrayez-les dans des répertoires nommés `C:\php` et `C:\php-devel`
6. Clonez le dépôt Git de FrankenPHP :

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. Installez les dépendances :

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. Configurez les variables d'environnement nécessaires (PowerShell) :

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. Exécutez les tests :

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. Construisez le binaire :

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## Construire localement les images Docker

Afficher le plan de compilation :

```console
docker buildx bake -f docker-bake.hcl --print
```

Construire localement les images FrankenPHP pour amd64 :

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

Construire localement les images FrankenPHP pour arm64 :

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

Construire à partir de zéro les images FrankenPHP pour arm64 & amd64 et les pousser sur Docker Hub :

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## Déboguer les erreurs de segmentation avec les builds statiques

1. Téléchargez la version de débogage du binaire FrankenPHP depuis GitHub ou créez votre propre build statique incluant des symboles de débogage :

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. Remplacez votre version actuelle de `frankenphp` par l'exécutable de débogage de FrankenPHP.
3. Démarrez FrankenPHP comme d'habitude (alternativement, vous pouvez directement démarrer FrankenPHP avec GDB : `gdb --args frankenphp run`).
4. Attachez-vous au processus avec GDB :

   ```console
   gdb -p `pidof frankenphp`
   ```

5. Si nécessaire, tapez `continue` dans le shell GDB
6. Faites planter FrankenPHP.
7. Tapez `bt` dans le shell GDB
8. Copiez la sortie

## Déboguer les erreurs de segmentation dans GitHub Actions

1. Ouvrir `.github/workflows/tests.yml`
2. Activer les symboles de débogage de la bibliothèque PHP

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. Activer `tmate` pour se connecter au conteneur

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. Se connecter au conteneur
5. Ouvrir `frankenphp.go`
6. Activer `cgosymbolizer`

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. Télécharger le module : `go get`
8. Dans le conteneur, vous pouvez utiliser GDB et similaires :

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. Quand le bug est corrigé, annulez tous les changements.

## Configuration de l'environnement de développement (WSL/Unix)

### Configuration initiale

Suivez les instructions pour [compiler depuis les sources](compile.md).
Les étapes supposent l'environnement suivant :

- Go installé dans `/usr/local/go`
- Sources de PHP clonées dans `~/php-src`
- PHP compilé dans : `/usr/local/bin/php`
- Sources de FrankenPHP clonées dans `~/frankenphp`

### Configuration de CLion pour le développement du code de liaison CGO et des sources de PHP

1. Installez CLion (sur votre système hôte)

   - Téléchargez-le depuis [JetBrains](https://www.jetbrains.com/clion/download/)
   - Lancez-le (sous Windows, dans WSL) :

     ```bash
     clion &>/dev/null
     ```

2. Ouvrez le projet dans CLion

   - Ouvrez CLion → Open → Sélectionnez le répertoire `~/frankenphp`
   - Ajoutez une chaîne de compilation : Settings → Build, Execution, Deployment → Custom Build Targets
   - Sélectionnez n'importe quelle Build Target, puis sous `Build` configurez un External Tool (appelez-le par exemple go build)
   - Créez un script wrapper nommé `go_compile_frankenphp.sh` qui compile frankenphp pour vous

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - Sous Program, sélectionnez `go_compile_frankenphp.sh`
   - Laissez Arguments vide
   - Working Directory : `~/frankenphp/caddy/frankenphp`

3. Configurez les Run Targets

   - Allez dans Run → Edit Configurations
   - Créez :
     - frankenphp :
       - Type : Native Application
       - Target : sélectionnez la cible `go build` que vous avez créée
       - Executable : `~/frankenphp/caddy/frankenphp/frankenphp`
       - Arguments : les arguments avec lesquels vous voulez démarrer frankenphp, par exemple `php-cli test.php`

4. Déboguez les fichiers Go depuis CLion

   - Faites un clic droit sur un fichier \*.go dans la vue Project à gauche
   - Override file type → C/C++

   Vous pouvez maintenant placer des points d'arrêt dans les fichiers C, C++ et Go.
   Pour obtenir la coloration syntaxique des imports de php-src, vous devrez peut-être indiquer les chemins d'inclusion à CLion. Créez un
   fichier `compile_flags.txt` dans `~/frankenphp` avec le contenu suivant :

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### Configuration de GoLand pour le développement de FrankenPHP

Utilisez GoLand pour l'essentiel du développement Go, mais son débogueur ne peut pas déboguer le code C.

1. Installez GoLand (sur votre système hôte)

   - Téléchargez-le depuis [JetBrains](https://www.jetbrains.com/go/download/)

     ```bash
     goland &>/dev/null
     ```

2. Ouvrez le projet dans GoLand

   - Lancez GoLand → Open → Sélectionnez le répertoire `~/frankenphp`

---

### Configuration Go

- Sélectionnez Go Build
  - Name : `frankenphp`
  - Run kind : Directory
- Directory : `~/frankenphp/caddy/frankenphp`
- Output directory : `~/frankenphp/caddy/frankenphp`
- Working directory : `~/frankenphp/caddy/frankenphp`
- Environment (à adapter selon la sortie de $(php-config ...)) :
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Go tool arguments : `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Program arguments : par exemple `php-cli -i`

Pour déboguer des fichiers C depuis GoLand

- Faites un clic droit sur un fichier \*.c dans la vue Project à gauche
- Override file type → Go

Vous pouvez maintenant placer des points d'arrêt dans les fichiers C, C++ et Go.

---

### Configuration de GoLand sous Windows

1. Suivez la [section Développement sous Windows](#développement-sous-windows)

2. Installez GoLand

   - Téléchargez-le depuis [JetBrains](https://www.jetbrains.com/go/download/)
   - Lancez GoLand

3. Ouvrez le projet dans GoLand

   - Sélectionnez **Open** → Choisissez le répertoire où vous avez cloné `frankenphp`

4. Configurez Go Build

   - Allez dans **Run** → **Edit Configurations**
   - Cliquez sur **+** et sélectionnez **Go Build**
   - Name : `frankenphp`
   - Run kind : **Directory**
   - Directory : `.\caddy\frankenphp`
   - Output directory : `.\caddy\frankenphp`
   - Working directory : `.\caddy\frankenphp`
   - Go tool arguments : `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Environment variables : voir la [section Développement sous Windows](#développement-sous-windows)
   - Program arguments : par exemple `php-server`

---

### Notes sur le débogage et l'intégration

- Utilisez CLion pour déboguer le fonctionnement interne de PHP et le code de liaison `cgo`
- Utilisez GoLand pour l'essentiel du développement et du débogage Go
- Si nécessaire, FrankenPHP peut être ajouté comme configuration d'exécution dans CLion pour un débogage C/Go unifié, mais la coloration syntaxique ne fonctionnera pas dans les fichiers Go

## Ressources diverses pour le développement

- [Intégration de PHP dans uWSGI](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [Intégration de PHP dans NGINX Unit](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [Intégration de PHP dans Go (go-php)](https://github.com/deuill/go-php)
- [Intégration de PHP dans Go (GoEmPHP)](https://github.com/mikespook/goemphp)
- [Intégration de PHP dans C++](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [Extending and Embedding PHP par Sara Golemon](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [Qu'est-ce que TSRMLS_CC, au juste ?](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [Bindings SDL](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Ressources liées à Docker

- [Définition du fichier Bake](https://docs.docker.com/build/customize/bake/file-definition/)
- [`docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## Commande utile

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## Traduire la documentation

Pour traduire la documentation et le site dans une nouvelle langue, procédez comme suit :

1. Créez un nouveau répertoire nommé avec le code ISO à 2 caractères de la langue dans le répertoire `docs/` de ce dépôt
2. Copiez tous les fichiers `.md` à la racine du répertoire `docs/` dans le nouveau répertoire (utilisez toujours la version anglaise comme source de traduction, car elle est toujours à jour).
3. Copiez les fichiers `README.md` et `CONTRIBUTING.md` du répertoire racine vers le nouveau répertoire.
4. Traduisez le contenu des fichiers, mais ne changez pas les noms de fichiers, ne traduisez pas non plus les chaînes commençant par `> [!` (c'est un balisage spécial pour GitHub).
5. Créez une Pull Request avec les traductions
6. Dans le [référentiel du site](https://github.com/dunglas/frankenphp-website/tree/main), copiez et traduisez les fichiers de traduction dans les répertoires `content/`, `data/` et `i18n/`.
7. Traduire les valeurs dans le fichier YAML créé.
8. Ouvrir une Pull Request sur le dépôt du site.
