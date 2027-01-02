---
title: Compiler FrankenPHP depuis les sources avec libphp.so
description: Compilez FrankenPHP à partir des sources sur Linux, macOS, FreeBSD et Windows, en liant PHP en tant que bibliothèque partagée via xcaddy ou go build, et ajoutez des modules Caddy et des extensions personnalisés.
---

# Compiler depuis les sources

Ce document explique comment créer un binaire FrankenPHP qui chargera PHP en tant que bibliothèque partagée.
C'est la méthode recommandée.

Alternativement, [des builds entièrement ou partiellement statiques](static.md) peuvent également être créés.

> [!NOTE]
>
> Pour compiler FrankenPHP sur Windows, suivez [la section Développement Windows de la documentation de contribution](https://frankenphp.dev/docs/contributing/#développement-sous-windows).

## Installer PHP

FrankenPHP est compatible avec PHP 8.2 et supérieur.

Seules les [versions de PHP prises en charge par le projet PHP](https://www.php.net/supported-versions.php) le sont, et uniquement leur dernière version corrective : PHP publie des correctifs de bogues et de sécurité dans les nouvelles versions correctives.

### Avec Homebrew (Linux et Mac)

La façon la plus simple d'installer une version de libphp compatible avec FrankenPHP est d'utiliser les paquets ZTS fournis par [Homebrew PHP](https://github.com/shivammathur/homebrew-php).

Tout d'abord, si ce n'est pas déjà fait, installez [Homebrew](https://brew.sh).

Ensuite, installez la variante ZTS de PHP, Brotli (optionnel, pour la prise en charge de la compression) et watcher (optionnel, pour la détection des changements de fichiers) :

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### En compilant PHP

Vous pouvez également compiler PHP à partir des sources avec les options nécessaires pour FrankenPHP en suivant ces étapes.

Tout d'abord, [récupérez les sources de PHP](https://www.php.net/downloads.php) et extrayez-les :

```console
tar xf php-*
cd php-*/
```

Ensuite, exécutez le script `configure` avec les options nécessaires pour votre plateforme.
Les indicateurs `./configure` suivants sont obligatoires, mais vous pouvez en ajouter d'autres, par exemple pour compiler des extensions ou des fonctionnalités supplémentaires.

#### Linux et FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

Utilisez le gestionnaire de paquets [Homebrew](https://brew.sh/) pour installer les dépendances obligatoires et optionnelles :

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

Puis exécutez le script de configuration :

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### Compiler PHP

Enfin, compilez et installez PHP :

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## Installer les dépendances optionnelles

Certaines fonctionnalités de FrankenPHP dépendent de dépendances système optionnelles qui doivent être installées.
Alternativement, ces fonctionnalités peuvent être désactivées en passant des tags de compilation au compilateur Go.

| Fonctionnalité                                  | Dépendance                                                                                            | Tag de compilation pour la désactiver |
| ----------------------------------------------- | ----------------------------------------------------------------------------------------------------- | ------------------------------------- |
| Compression Brotli                              | [Brotli](https://github.com/google/brotli)                                                            | nobrotli                              |
| Redémarrer les workers lors d'un changement de fichier | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                  | nowatcher                             |
| [Mercure](mercure.md)                           | [Bibliothèque Go Mercure](https://pkg.go.dev/github.com/dunglas/mercure) (installée automatiquement, sous licence AGPL) | nomercure                             |

## Compiler l'application Go

Vous pouvez maintenant construire le binaire final.

### Utiliser xcaddy

La méthode recommandée est d'utiliser [xcaddy](https://github.com/caddyserver/xcaddy) pour compiler FrankenPHP.
`xcaddy` facilite également l'ajout de [modules Caddy personnalisés](https://caddyserver.com/docs/modules/) et d'extensions FrankenPHP :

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
    # Ajoutez des modules Caddy supplémentaires et des extensions FrankenPHP ici
    # optionnellement, si vous souhaitez compiler à partir de vos sources frankenphp :
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

Pour compiler sans Brotli, ajoutez `nobrotli` à `XCADDY_GO_BUILD_FLAGS` et supprimez
`--with github.com/dunglas/caddy-cbrotli` de la commande ci-dessus.
Le tag de compilation désactive la prise en charge de Brotli par FrankenPHP, mais ne supprime pas les modules Caddy inclus explicitement.
Conserver le module `caddy-cbrotli` nécessite toujours la bibliothèque Brotli, même avec `nobrotli`.

> [!TIP]
>
> Si vous utilisez musl libc (par défaut sur Alpine Linux) et Symfony,
> vous devrez peut-être augmenter la taille de la pile par défaut.
> Sinon, vous risquez d'obtenir des erreurs telles que `PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression`
>
> Pour ce faire, modifiez la variable d'environnement `XCADDY_GO_BUILD_FLAGS` par quelque chose comme
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> (modifiez la valeur de la taille de la pile en fonction des besoins de votre application).

### Sans xcaddy

Alternativement, il est possible de compiler FrankenPHP sans `xcaddy` en utilisant directement la commande `go` :

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

Pour compiler sans Brotli, ajoutez `nobrotli` à la liste des `-tags` ci-dessus.
Cela exclut également le module Caddy Brotli importé par la commande groupée, de sorte que la bibliothèque Brotli n'est pas requise.
