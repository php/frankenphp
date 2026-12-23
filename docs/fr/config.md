---
title: Configuration de FrankenPHP avec Caddyfile, php.ini et variables d'environnement
description: Configurez FrankenPHP et Caddy via Caddyfile, JSON, ou des variables d'environnement, y compris le réglage du runtime PHP, le mode worker, la surveillance de fichiers et les options de module.
---

# Configuration

FrankenPHP, Caddy, ainsi que les modules [Mercure](mercure.md) et [Vulcain](https://vulcain.rocks) peuvent être configurés à l'aide [des formats pris en charge par Caddy](https://caddyserver.com/docs/getting-started#your-first-config).

Le format le plus courant est le `Caddyfile`, un format texte simple et facilement lisible par les humains.
Par défaut, FrankenPHP recherchera un `Caddyfile` dans le répertoire courant.
Vous pouvez spécifier un chemin personnalisé avec l'option `-c` ou `--config`.

Un `Caddyfile` minimal pour servir une application PHP est présenté ci-dessous :

```caddyfile
# Le nom d'hôte auquel répondre
localhost

# Optionnellement, le répertoire à partir duquel servir les fichiers, sinon le répertoire courant sera utilisé par défaut
#root public/
php_server
```

Un `Caddyfile` plus avancé, activant davantage de fonctionnalités et fournissant des variables d'environnement pratiques, est disponible [dans le dépôt FrankenPHP](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile),
et avec les images Docker.

PHP lui-même peut être configuré [en utilisant un fichier `php.ini`](https://www.php.net/manual/configuration.file.php).

Selon votre méthode d'installation, FrankenPHP et l'interpréteur PHP chercheront les fichiers de configuration aux emplacements décrits ci-dessous.

## Docker

FrankenPHP :

- `/etc/frankenphp/Caddyfile` : le fichier de configuration principal
- `/etc/frankenphp/Caddyfile.d/*.caddyfile` : fichiers de configuration additionnels qui sont chargés automatiquement

PHP :

- `php.ini` : `/usr/local/etc/php/php.ini` (aucun `php.ini` n'est fourni par défaut)
- fichiers de configuration supplémentaires : `/usr/local/etc/php/conf.d/*.ini`
- Extensions PHP : `/usr/local/lib/php/extensions/no-debug-zts-<YYYYMMDD>/`
- Vous devriez copier un modèle officiel fourni par le projet PHP :

```dockerfile
FROM dunglas/frankenphp

# Production :
RUN cp $PHP_INI_DIR/php.ini-production $PHP_INI_DIR/php.ini

# Ou développement :
RUN cp $PHP_INI_DIR/php.ini-development $PHP_INI_DIR/php.ini
```

## Packages RPM et Debian

FrankenPHP :

- `/etc/frankenphp/Caddyfile` : le fichier de configuration principal
- `/etc/frankenphp/Caddyfile.d/*.caddyfile` : fichiers de configuration additionnels qui sont chargés automatiquement

PHP :

- `php.ini` : `/etc/php-zts/php.ini` (un fichier `php.ini` avec des préréglages de production est fourni par défaut)
- fichiers de configuration supplémentaires : `/etc/php-zts/conf.d/*.ini`

## Binaire statique

FrankenPHP :

- Dans le répertoire de travail actuel : `Caddyfile`

PHP :

- `php.ini` : Le répertoire dans lequel `frankenphp run` ou `frankenphp php-server` est exécuté, puis `/etc/frankenphp/php.ini`
- fichiers de configuration supplémentaires : `/etc/frankenphp/php.d/*.ini`
- Extensions PHP : ne peuvent pas être chargées, intégrez-les au binaire lui-même
- copiez l'un des fichiers `php.ini-production` ou `php.ini-development` fournis [dans les sources de PHP](https://github.com/php/php-src/).

## Configuration du Caddyfile

Les [directives HTTP](https://caddyserver.com/docs/caddyfile/concepts#directives) `php_server` ou `php` peuvent être utilisées dans les blocs de site pour servir votre application PHP.

Exemple minimal :

```caddyfile
localhost {
	# Activer la compression (optionnel)
	encode zstd br gzip
	# Exécuter les fichiers PHP dans le répertoire courant et servir les assets
	php_server
}
```

Vous pouvez également configurer explicitement FrankenPHP en utilisant l'[option globale](https://caddyserver.com/docs/caddyfile/concepts#global-options) `frankenphp` :

```caddyfile
{
	frankenphp {
		num_threads <num_threads> # Définit le nombre de threads PHP à démarrer pour les requêtes non servies par un worker, les threads worker s'ajoutant à cela. Par défaut : ce qu'il reste de 2x le nombre de CPUs disponibles une fois que les workers ont leurs threads, un au minimum.
		max_threads <num_threads> # Limite le nombre de threads PHP pouvant s'exécuter simultanément, workers inclus. Par défaut : les threads démarrés au démarrage. Peut être défini à 'auto'.
		max_wait_time <duration> # Définit le temps maximum pendant lequel une requête peut attendre un thread PHP libre avant d'être interrompue. Par défaut : désactivé.
		max_idle_time <duration> # Définit le temps maximum pendant lequel un thread auto-dimensionné peut être inactif avant d'être désactivé. Par défaut : 5s.
		max_requests <num> # (expérimental) Définit le nombre maximum de requêtes qu'un thread PHP traitera avant d'être redémarré, utile pour atténuer les fuites de mémoire. S'applique aux threads réguliers et aux threads worker. Par défaut : 0 (illimité).
		php_ini <key> <value> # Définit une directive php.ini. Peut être utilisé plusieurs fois pour définir plusieurs directives.
		worker {
			file <path> # Définit le chemin vers le script worker.
			num <num> # Définit le nombre de threads PHP à démarrer, par défaut 2x le nombre de CPUs disponibles.
			env <key> <value> # Définit une variable d'environnement supplémentaire avec la valeur donnée. Peut être spécifié plusieurs fois pour plusieurs variables d'environnement.
			watch <path> # Définit le chemin d'accès à surveiller pour les modifications de fichiers. Peut être spécifié plusieurs fois pour plusieurs chemins.
			name <name> # Définit le nom du worker, utilisé dans les journaux et les métriques. Par défaut : chemin absolu du fichier du worker
			max_consecutive_failures <num> # Définit le nombre maximum d'échecs consécutifs avant que le worker ne soit considéré comme défaillant, -1 signifie que le worker redémarre toujours. Par défaut : 6.
		}
	}
}

# ...
```

Vous pouvez également utiliser la forme courte de l'option `worker` en une seule ligne :

```caddyfile
{
	frankenphp {
		worker <file> <num>
	}
}

# ...
```

Vous pouvez aussi définir plusieurs workers si vous servez plusieurs applications sur le même serveur :

```caddyfile
app.example.com {
    root /path/to/app/public
	php_server {
		root /path/to/app/public # permet une meilleure mise en cache
		worker index.php <num>
	}
}

other.example.com {
    root /path/to/other/public
	php_server {
		root /path/to/other/public
		worker index.php <num>
	}
}

# ...
```

L'utilisation de la directive `php_server` est généralement ce dont vous avez besoin,
mais si vous avez besoin d'un contrôle total, vous pouvez utiliser la directive de niveau inférieur `php`.
La directive `php` transmet toutes les entrées à PHP, au lieu de vérifier d'abord si
c'est un fichier PHP ou pas. En savoir plus à ce sujet dans la [page des performances](performance.md#try_files).
Une requête dont le chemin ne contient aucune des extensions `split_path` reçoit un 404, sauf si un worker la gère.

Utiliser la directive `php_server` est équivalent à cette configuration :

```caddyfile
route {
	# Ajoute un slash final pour les requêtes de répertoire
	@canonicalPath {
		file {path}/index.php
		not path */
	}
	redir @canonicalPath ./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query} 308
	# Si le fichier demandé n'existe pas, essayer les fichiers index
	@indexFiles file {
		try_files {path} {path}/index.php index.php
		split_path .php
	}
	rewrite @indexFiles {http.matchers.file.relative}
	# FrankenPHP!
	@phpFiles path *.php
	php @phpFiles
	file_server
}
```

Les directives `php_server` et `php` disposent des options suivantes :

```caddyfile
php_server [<matcher>] {
	root <directory> # Définit le dossier racine du site. Par défaut : la directive `root`.
	split_path <delim...> # Définit les sous-chaînes pour diviser l'URI en deux parties. La première sous-chaîne correspondante qui termine un segment de chemin sera utilisée pour diviser le "path info" du chemin. La première partie est suffixée avec la sous-chaîne correspondante et sera considérée comme le nom réel de la ressource (script CGI). La seconde partie sera définie à PATH_INFO pour que le script l'utilise. Par défaut : `.php`
	resolve_root_symlink false # Désactive la résolution du répertoire `root` à sa valeur réelle en évaluant un lien symbolique, s'il en existe un (activé par défaut).
	name <name> # Définit le nom de ce serveur, utilisé pour attribuer les workers, les métriques et les logs. Par défaut : le premier matcher d'hôte de la route englobante, ou la première adresse d'écoute.
	env <key> <value> # Définit une variable d'environnement supplémentaire à la valeur donnée. Peut être spécifié plusieurs fois pour plusieurs variables d'environnement.
	file_server off # Désactive la directive file_server intégrée.
	file_server { # Configure la directive file_server intégrée. Accepte toutes les options de file_server sauf root, par ex. `precompressed zstd br gzip`.
		<options...>
	}
	request_body_timeout <duration> # Définit un délai d'inactivité sur les lectures du corps de la requête : un client bloqué (POST lent) est coupé avec une erreur 408 et le script ne s'exécute pas sur le corps partiel, tandis qu'un téléversement régulier de n'importe quelle taille réussit. Par défaut : 60s. Définir à 0 pour désactiver.
	worker { # Crée un worker spécifique à ce serveur. Peut être spécifié plusieurs fois pour plusieurs workers.
		file <path> # Définit le chemin vers le script worker, peut être relatif à la racine de php_server
		num <num> # Définit le nombre de threads PHP à démarrer, par défaut 2x le nombre de CPUs disponibles
		name <name> # Définit le nom du worker, utilisé dans les logs et les métriques. Par défaut : chemin absolu du fichier du worker. Suffixé par un nombre si le nom est déjà utilisé.
		watch <path> # Définit le chemin à surveiller pour les modifications de fichiers. Peut être spécifié plusieurs fois pour plusieurs chemins.
		env <key> <value> # Définit une variable d'environnement supplémentaire à la valeur donnée. Peut être spécifié plusieurs fois pour plusieurs variables d'environnement. Les variables d'environnement pour ce worker sont également héritées du parent php_server, mais peuvent être écrasées ici.
		match <path> # fait correspondre le worker à un motif de chemin. Écrase try_files et ne peut être utilisé que dans la directive php_server.
	}
	worker <other_file> <num> # Peut également utiliser la forme courte comme dans le bloc frankenphp global.
}
```

### Surveillance pour les modifications de fichiers

Puisque les workers ne démarrent votre application qu'une seule fois et la maintiennent en mémoire, toute modification
apportée à vos fichiers PHP ne sera pas prise en compte immédiatement.

Les workers peuvent à la place être redémarrés lors de modifications de fichiers via la directive `watch`.
C'est utile pour les environnements de développement.

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch
		}
	}
}
```

Cette fonctionnalité est souvent utilisée en combinaison avec [le rechargement à chaud](hot-reload.md).

Si le répertoire `watch` n'est pas spécifié, il se repliera sur `./**/*.{env,php,twig,yaml,yml}`,
ce qui surveille tous les fichiers `.env`, `.php`, `.twig`, `.yaml` et `.yml` dans le répertoire et les sous-répertoires
où le processus FrankenPHP a été démarré. Vous pouvez également spécifier un ou plusieurs répertoires via un
[motif de nom de fichier shell](https://pkg.go.dev/path/filepath#Match) :

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch /path/to/app # surveille tous les fichiers dans tous les sous-répertoires de /path/to/app
			watch /path/to/app/*.php # surveille les fichiers se terminant par .php dans /path/to/app
			watch /path/to/app/**/*.php # surveille les fichiers PHP dans /path/to/app et ses sous-répertoires
			watch /path/to/app/**/*.{php,twig} # surveille les fichiers PHP et Twig dans /path/to/app et ses sous-répertoires
		}
	}
}
```

- Le motif `**` indique une surveillance récursive
- Les répertoires peuvent également être relatifs (par rapport à l'endroit où le processus FrankenPHP est démarré)
- Si vous avez défini plusieurs workers, ils seront tous redémarrés lorsqu'un fichier change
- Soyez prudent avec la surveillance des fichiers créés au moment de l'exécution (comme les logs) car ils peuvent provoquer des redémarrages de workers non désirés.

Le système de surveillance des fichiers est basé sur [e-dant/watcher](https://github.com/e-dant/watcher).

## Faire correspondre le worker à un chemin

Dans les applications PHP traditionnelles, les scripts sont toujours placés dans le répertoire public.
C'est également le cas pour les scripts worker, qui sont traités comme n'importe quel autre script PHP.
Si vous souhaitez plutôt placer le script worker en dehors du répertoire public, vous pouvez le faire via la directive `match`.

La directive `match` est une alternative optimisée à `try_files` disponible uniquement à l'intérieur de `php_server` et `php`.
L'exemple suivant servira toujours un fichier dans le répertoire public s'il est présent
et transmettra sinon la requête au worker correspondant au motif de chemin.

```caddyfile
php_server {
	worker {
		file /path/to/worker.php # le fichier peut être en dehors du chemin public
		match /api/* # toutes les requêtes commençant par /api/ seront traitées par ce worker
	}
}
```

Lorsque `match` route une requête vers un worker, `PATH_INFO` et `DOCUMENT_URI` sont toujours vides. `SCRIPT_NAME` et `PHP_SELF` nomment le script worker lorsqu'il se trouve dans la racine du document, et sont vides sinon.

## Redémarrage des threads après un certain nombre de requêtes (expérimental)

FrankenPHP peut redémarrer automatiquement les threads PHP après qu'ils aient traité un nombre donné de requêtes.
Lorsqu'un thread atteint la limite, il est entièrement redémarré,
nettoyant toute la mémoire et l'état. Les autres threads continuent de servir les requêtes pendant le redémarrage.

Si vous remarquez que la mémoire augmente avec le temps, le correctif idéal est de signaler la fuite
au responsable de l'extension ou de la bibliothèque concernée.
Mais lorsque le correctif dépend d'un tiers que vous ne contrôlez pas,
`max_requests` offre une solution de contournement pragmatique et espérons-le temporaire pour la production :

```caddyfile
{
	frankenphp {
		max_requests 500
	}
}
```

## Variables d'environnement

Les variables d'environnement suivantes peuvent être utilisées pour injecter des directives Caddy dans le `Caddyfile` sans le modifier :

- `SERVER_NAME` : modifie [les adresses sur lesquelles écouter](https://caddyserver.com/docs/caddyfile/concepts#addresses), les noms d'hôtes fournis seront également utilisés pour le certificat TLS généré
- `SERVER_ROOT` : modifie le répertoire racine du site, par défaut `public/`
- `CADDY_GLOBAL_OPTIONS` : injecte [des options globales](https://caddyserver.com/docs/caddyfile/options)
- `FRANKENPHP_CONFIG` : injecte la configuration sous la directive `frankenphp`

Comme pour les SAPI FPM et CLI, les variables d'environnement sont exposées par défaut dans la superglobale `$_SERVER`.

La valeur `S` de [la directive PHP `variables_order`](https://www.php.net/manual/ini.core.php#ini.variables-order) est toujours équivalente à `ES` indépendamment de l'emplacement de `E` ailleurs dans cette directive.

## Configuration PHP

Pour charger [des fichiers de configuration PHP supplémentaires](https://www.php.net/manual/configuration.file.php#configuration.file.scan),
la variable d'environnement `PHP_INI_SCAN_DIR` peut être utilisée.
Lorsqu'elle est définie, PHP chargera tous les fichiers avec l'extension `.ini` présents dans les répertoires indiqués.

Vous pouvez également modifier la configuration PHP en utilisant la directive `php_ini` dans le `Caddyfile` :

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M

        # ou

        php_ini {
            memory_limit 256M
            max_execution_time 15
        }
    }
}
```

### Désactiver HTTPS

Par défaut, FrankenPHP activera automatiquement HTTPS pour tous les noms d'hôte, y compris `localhost`.
Si vous souhaitez désactiver HTTPS (par exemple dans un environnement de développement), vous pouvez définir la variable d'environnement `SERVER_NAME` à `http://` ou `:80`.

Alternativement, vous pouvez utiliser toutes les autres méthodes décrites dans la [documentation de Caddy](https://caddyserver.com/docs/automatic-https#activation).

Si vous souhaitez utiliser HTTPS avec l'adresse IP `127.0.0.1` au lieu du nom d'hôte `localhost`, veuillez lire la section sur [les problèmes connus](known-issues.md#utilisation-de-https127001-avec-docker).

### Full duplex (HTTP/1)

Lors de l'utilisation de HTTP/1.x, il peut être souhaitable d'activer le mode full-duplex pour permettre d'écrire une réponse avant que l'intégralité du corps
n'ait été lue (par exemple : [Mercure](mercure.md), WebSocket, Server-Sent Events, etc.).

Il s'agit d'une configuration optionnelle qui doit être ajoutée aux options globales dans le `Caddyfile` :

```caddyfile
{
  servers {
    enable_full_duplex
  }
}
```

> [!CAUTION]
>
> L'activation de cette option peut provoquer un blocage (deadlock) des anciens clients HTTP/1.x qui ne prennent pas en charge le full-duplex.

Cela peut également être configuré en utilisant la configuration d'environnement `CADDY_GLOBAL_OPTIONS` :

```sh
CADDY_GLOBAL_OPTIONS="servers {
  enable_full_duplex
}"
```

Vous trouverez plus d'informations sur ce paramètre dans la [documentation de Caddy](https://caddyserver.com/docs/caddyfile/options#enable-full-duplex).

### Limite de taille du corps de la requête

Pour limiter la taille des corps de requête, utilisez la directive [`request_body`](https://caddyserver.com/docs/caddyfile/directives/request_body) :

```caddyfile
request_body {
	max_size 10MB
}
```

Les requêtes avec un corps plus volumineux reçoivent une réponse `413 Request Entity Too Large`.
Si PHP lit le corps avant le démarrage du script (requêtes `POST` avec un `Content-Type`, tels que les formulaires et les envois de fichiers), le script ne s'exécute pas.
Si le script lit le corps lui-même, via `php://input` ou `request_parse_body()`, la lecture lève une exception `FrankenPHP\RequestBodyTooLargeException` dès que la limite est atteinte, de sorte qu'un corps tronqué n'est jamais confondu avec un corps complet.

### Corps de requête incomplets

Si le corps ne peut pas être lu entièrement (le client ferme la connexion avant la fin du corps, le corps se termine avant le `Content-Length` annoncé, un corps envoyé par morceaux n'est pas terminé, un flux HTTP/2 ou HTTP/3 est réinitialisé, ou `request_body_timeout` expire), FrankenPHP rejette la requête avec une réponse `400 Bad Request`, ou `408 Request Timeout` en cas de délai dépassé.
Si PHP lit le corps avant le démarrage du script, le script ne s'exécute pas.
Si le script lit le corps lui-même, via `php://input` ou `request_parse_body()`, la lecture lève une exception `FrankenPHP\RequestBodyIncompleteException`, de sorte qu'un corps tronqué n'est jamais confondu avec un corps complet. Si aucun en-tête n'a encore été envoyé, la réponse 400 ou 408 remplace la sortie du script.
`FrankenPHP\RequestBodyIncompleteException` et `FrankenPHP\RequestBodyTooLargeException` étendent toutes deux `FrankenPHP\RequestBodyException`, un seul `catch` permet donc de gérer les deux. Après l'une ou l'autre, `php://input` renvoie une chaîne vide.

## Activer le mode debug

Lors de l'utilisation de l'image Docker, définissez la variable d'environnement `CADDY_GLOBAL_OPTIONS` sur `debug` pour activer le mode debug :

```console
docker run -v $PWD:/app/public \
    -e CADDY_GLOBAL_OPTIONS=debug \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Autocomplétion pour le shell

FrankenPHP intègre un support natif d'autocomplétion pour Bash, Zsh, Fish et PowerShell. Cela permet l'autocomplétion pour toutes les commandes (y compris les commandes personnalisées comme `php-server`, `php-cli` et `extension-init`) et leurs options.

### Bash

Pour charger les complétions dans votre session shell actuelle :

```console
source <(frankenphp completion bash)
```

Pour charger les complétions à chaque nouvelle session, exécutez :

**Linux :**

```console
frankenphp completion bash > /usr/share/bash-completion/completions/frankenphp
```

**macOS :**

```console
frankenphp completion bash > $(brew --prefix)/share/bash-completion/completions/frankenphp
```

### Zsh

Si l'autocomplétion du shell n'est pas déjà activée dans votre environnement, vous devez l'activer. Vous pouvez exécuter ceci une seule fois :

```console
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

Pour charger les complétions pour chaque session, exécutez une seule fois :

```console
frankenphp completion zsh > "${fpath[1]}/_frankenphp"
```

Vous devrez démarrer un nouveau shell pour que cette configuration prenne effet.

### Fish

Pour charger les complétions dans votre session shell actuelle :

```console
frankenphp completion fish | source
```

Pour charger les complétions à chaque nouvelle session, exécutez une seule fois :

```console
frankenphp completion fish > ~/.config/fish/completions/frankenphp.fish
```

### PowerShell

Pour charger les complétions dans votre session shell actuelle :

```powershell
frankenphp completion powershell | Out-String | Invoke-Expression
```

Pour charger les complétions à chaque nouvelle session, exécutez une seule fois :

```powershell
frankenphp completion powershell | Out-File -FilePath (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")
Add-Content -Path $PROFILE -Value '. (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")'
```

Vous devrez démarrer un nouveau shell pour que cette configuration prenne effet.
