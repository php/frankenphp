---
title: Guide d'optimisation des performances de FrankenPHP
description: "Optimisez FrankenPHP pour un débit plus élevé et une latence plus faible : nombre de threads, mode worker, glibc vs musl, runtime Go, OPcache, JIT et options du Caddyfile."
---

# Performance

Par défaut, FrankenPHP essaie d'offrir un bon compromis entre performance et facilité d'utilisation.
Cependant, il est possible d'améliorer considérablement les performances en utilisant une configuration appropriée.

## Ajuster les threads et les workers de FrankenPHP

Par défaut, FrankenPHP démarre deux fois plus de threads et de workers (en mode worker) que le nombre de cœurs de CPU disponibles.

Les valeurs appropriées dépendent fortement de la manière dont votre application est écrite, de ce qu'elle fait et de votre matériel.
Nous recommandons vivement de modifier ces valeurs. Pour une stabilité optimale du système, il est recommandé d'avoir `max_threads` x `memory_limit` < `available_memory`, car `max_threads` limite l'ensemble des threads exécutés par le processus.

Pour trouver les bonnes valeurs, il est préférable d'effectuer des tests de charge simulant le trafic réel.
[k6](https://k6.io) et [Gatling](https://gatling.io) sont de bons outils pour cela.

Pour configurer le nombre de threads, utilisez l'option `num_threads` de la directive globale `frankenphp`.

Pour changer le nombre de workers, utilisez l'option `num` de la section `worker` de la directive `frankenphp`.

`num_threads` compte les threads qui servent les requêtes qu'aucun worker ne sert, et les threads démarrés par un worker s'y ajoutent : attribuer davantage de threads à un worker ne retire donc jamais de capacité au reste du site. `max_threads` limite l'ensemble du processus, workers inclus, et c'est ce que borne l'heuristique mémoire de `auto`. Le log de démarrage indique le total obtenu, sous les noms `total_threads` et `worker_threads`.

### `max_threads`

Bien qu'il soit toujours préférable de savoir exactement à quoi ressemblera votre trafic, les applications réelles
ont tendance à être plus imprévisibles. La [configuration](config.md#configuration-du-caddyfile) `max_threads` permet à FrankenPHP de créer automatiquement des threads supplémentaires au moment de l'exécution, jusqu'à la limite spécifiée.
`max_threads` peut vous aider à déterminer le nombre de threads dont vous avez besoin pour gérer votre trafic et peut rendre le serveur plus résistant aux pics de latence.
Si elle est fixée à `auto`, la limite sera estimée en divisant la mémoire disponible par la valeur de `memory_limit` dans votre `php.ini`.
La mémoire disponible est celle du système, plafonnée par la limite de mémoire du runtime Go : `frankenphp run` et `frankenphp php-server`
la fixent à 90 % de la limite de mémoire du conteneur, ou de la mémoire du système s'il n'y en a pas (`AUTOMEMLIMIT` modifie ce ratio),
et `GOMEMLIMIT` la définit explicitement. Si ce n'est pas possible, par exemple en dehors de Linux sans `GOMEMLIMIT`,
`auto` prendra par défaut le double des threads lancés au démarrage. Gardez à l'esprit que `auto` peut fortement sous-estimer le nombre de threads nécessaires.
`max_threads` est similaire à [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children) de PHP-FPM. La principale différence est que FrankenPHP utilise des threads au lieu de
processus et les délègue automatiquement à différents scripts worker et au 'mode classique' selon les besoins.

## Mode worker pour un débit plus élevé

Activer [le mode worker de FrankenPHP](worker.md) améliore considérablement les performances,
mais votre application doit être adaptée pour être compatible avec ce mode :
vous devez créer un script worker et vous assurer que l'application n'a pas de fuite de mémoire.

## Éviter musl en production : préférer les builds glibc

La variante Alpine Linux des images Docker officielles et les binaires par défaut que nous fournissons utilisent [la bibliothèque musl](https://musl.libc.org).

PHP est connu pour être [plus lent](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381) lorsqu'il utilise cette bibliothèque C alternative au lieu de la bibliothèque GNU traditionnelle,
surtout lorsqu'il est compilé en mode ZTS (_thread-safe_), ce qui est nécessaire pour FrankenPHP. La différence peut être significative dans un environnement fortement multithreadé.

En outre, [certains bogues ne se produisent que lors de l'utilisation de musl](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl).

Dans les environnements de production, nous recommandons d'utiliser FrankenPHP lié à glibc, compilé avec un niveau d'optimisation approprié.

Cela peut être réalisé en utilisant les images Docker Debian, en utilisant [les paquets .deb, .rpm ou .apk proposés par l'un de nos mainteneurs](https://pkgs.henderkes.com), ou en [compilant FrankenPHP à partir des sources](compile.md).

Pour des conteneurs plus légers ou plus sécurisés, vous pourriez envisager [une image Debian renforcée](docker.md#renforcer-la-sécurité-des-images) plutôt qu'Alpine.

## Configuration du runtime Go pour FrankenPHP

FrankenPHP est écrit en Go.

En général, le runtime Go ne nécessite pas de configuration particulière, mais dans certaines circonstances,
une configuration spécifique améliore les performances.

Vous voudrez probablement mettre la variable d'environnement `GODEBUG` à `cgocheck=0` (la valeur par défaut dans les images Docker de FrankenPHP).

Si vous exécutez FrankenPHP dans des conteneurs (Docker, Kubernetes, LXC...) et que vous limitez la mémoire disponible pour les conteneurs,
mettez la variable d'environnement `GOMEMLIMIT` à la quantité de mémoire disponible.

Pour plus de détails, [lisez la référence des variables d'environnement du runtime Go](https://pkg.go.dev/runtime#hdr-Environment_Variables) afin de tirer le meilleur parti du runtime.

## `file_server`

Par défaut, la directive `php_server` met automatiquement en place un serveur de fichiers
pour servir les fichiers statiques (assets) stockés dans le répertoire racine.

Cette fonctionnalité est pratique, mais a un coût.
Pour la désactiver, utilisez la configuration suivante :

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

En plus des fichiers statiques et des fichiers PHP, `php_server` essaiera aussi de servir les fichiers d'index
et d'index de répertoire de votre application (`/path/` -> `/path/index.php`). Si vous n'avez pas besoin des index de répertoires,
vous pouvez les désactiver en définissant explicitement `try_files` comme ceci :

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # l'ajout explicite de la racine ici permet une meilleure mise en cache
}
```

Cela permet de réduire considérablement le nombre d'opérations inutiles sur les fichiers (environ 6 % de temps CPU en moins par requête pour une application Symfony en mode worker).
Un équivalent worker de la configuration précédente serait :

```caddyfile
route {
    php_server { # utilisez "php" au lieu de "php_server" si vous n'avez pas du tout besoin du serveur de fichiers
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # envoie toutes les requêtes directement au worker
        }
    }
}
```

Une approche alternative avec 0 opérations inutiles sur le système de fichiers serait d'utiliser la directive `php`
et de diviser les fichiers de PHP par chemin. Cette approche fonctionne bien si votre application entière est servie par un seul fichier d'entrée.
Un exemple de [configuration](config.md#configuration-du-caddyfile) qui sert des fichiers statiques derrière un dossier `/assets` pourrait ressembler à ceci :

```caddyfile
# Caddyfile : séparer les assets statiques et les requêtes PHP pour éviter les recherches dans le système de fichiers
route {
    @assets {
        path /assets/*
    }

    # tout ce qui se trouve derrière /assets est géré par le serveur de fichiers
    file_server @assets {
        root /root/to/your/app
    }

    # tout ce qui n'est pas dans /assets est géré par votre fichier PHP d'index ou worker
    rewrite index.php
    php {
        root /root/to/your/app # l'ajout explicite de la racine ici permet une meilleure mise en cache
    }
}
```

## Éviter les placeholders du Caddyfile dans les chemins critiques

Vous pouvez utiliser des [_placeholders_](https://caddyserver.com/docs/conventions#placeholders) dans les directives `root` et `env`.
Cependant, cela empêche la mise en cache de ces valeurs et a un coût important en termes de performances.

Si possible, évitez les _placeholders_ dans ces directives.

## `resolve_root_symlink`

Par défaut, si le _document root_ est un lien symbolique, il est automatiquement résolu par FrankenPHP (c'est nécessaire pour le bon fonctionnement de PHP).
Si la racine du document n'est pas un lien symbolique, vous pouvez désactiver cette fonctionnalité.

```caddyfile
php_server {
    resolve_root_symlink false
}
```

Cela améliorera les performances si la directive `root` contient des [_placeholders_](https://caddyserver.com/docs/conventions#placeholders).
Le gain sera négligeable dans les autres cas.

## Performances de la journalisation de FrankenPHP

La journalisation est évidemment très utile, mais, par définition, elle nécessite des opérations d'_I/O_ et des allocations de mémoire,
ce qui réduit considérablement les performances.
Assurez-vous de [définir le niveau de journalisation](https://caddyserver.com/docs/caddyfile/options#log) correctement,
et de ne journaliser que ce qui est nécessaire.

## Optimiser les performances de PHP pour FrankenPHP

FrankenPHP utilise l'interpréteur PHP officiel.
Toutes les optimisations de performances habituelles liées à PHP s'appliquent à FrankenPHP.

En particulier :

- vérifiez que [OPcache](https://www.php.net/manual/book.opcache.php) est installé, activé et correctement configuré
- activez [les optimisations de l'autoloader de Composer](https://getcomposer.org/doc/articles/autoloader-optimization.md)
- assurez-vous que le cache `realpath` est suffisamment grand pour les besoins de votre application
- utilisez le [pré-chargement](https://www.php.net/manual/opcache.preloading.php)

Pour plus de détails, lisez [la documentation de Symfony sur l'optimisation des performances](https://symfony.com/doc/current/performance.html)
(la plupart des conseils sont utiles même si vous n'utilisez pas Symfony).

### OPcache

Les limites par défaut d'OPcache sont dimensionnées pour de petites applications.
Pour une application basée sur un framework en production, augmentez-les :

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

Avec `opcache.validate_timestamps` défini à `0`, PHP ne vérifie jamais si les scripts ont changé :
redémarrez le processus FrankenPHP après chaque déploiement, car recharger la configuration ou redémarrer les workers conserve les scripts en cache.

### JIT

PHP est livré avec son [compilateur JIT](https://www.php.net/manual/opcache.configuration.php#ini.opcache.jit) désactivé.
Activer le JIT de type _tracing_ accélère la plupart des applications, en particulier en mode worker :

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.jit tracing
		}
	}
}
```

Mesures sous Linux avec PHP 8.6, en temps CPU par requête :

| Application | Mode classique | Mode worker          |
| ----------- | -------------- | -------------------- |
| Symfony     | -5 %           | -10 % à -15 %        |
| Laravel     | -6 %           | -7 % à -13 % (Octane) |

Le JIT stocke le code compilé dans un tampon de 64 Mo par défaut (`opcache.jit_buffer_size`).
Si `opcache_get_status()['jit']['buffer_free']` tombe à `0`, le JIT cesse de compiler du nouveau code : augmentez la taille du tampon.

Si vous rencontrez des plantages avec le JIT, désactivez-le avec `opcache.jit disable` et [signalez le bug](https://github.com/php/php-src/issues).

## Utiliser la forme canonique des noms d'en-têtes HTTP

FrankenPHP stocke les en-têtes de réponse sous la forme canonique de Go :
la première lettre et chaque lettre suivant un trait d'union sont en majuscules, les autres en minuscules (`Content-Type`, `X-Request-Id`).
Lorsqu'un nom d'en-tête défini avec `header()`, ou via un framework comme avec `$response->headers->set()` de Symfony, est en minuscules,
Go en alloue une copie canonique pour chaque réponse.

```php
header('x-request-id: '.$id); // copié en "X-Request-Id" à chaque réponse
header('X-Request-Id: '.$id); // utilisé tel quel
```

Chaque nom en minuscules coûte environ 15 ns et une petite allocation par réponse.
Le gain est faible mais gratuit : les noms d'en-têtes sont insensibles à la casse, et Apache et NGINX avec PHP-FPM traitent les deux graphies de la même manière.

Conservez la graphie habituelle des noms contenant des acronymes, comme `ETag` et `WWW-Authenticate`.

## Diviser le pool de threads de FrankenPHP pour les endpoints lents

Il est courant que les applications interagissent avec des services externes lents, comme une
API qui a tendance à être peu fiable sous forte charge ou qui met constamment plus de 10 secondes à répondre.
Dans de tels cas, il peut être bénéfique de diviser le pool de threads pour avoir des pools "lents" dédiés.
Cela empêche les points d'accès lents de consommer toutes les ressources/threads du serveur et
limite la concurrence des requêtes se dirigeant vers le point d'accès lent, à l'instar d'un
pool de connexions.

```caddyfile
# Caddyfile : pool de threads FrankenPHP dédié aux endpoints lents
example.com {
    php_server {
        root /app/public # la racine de votre application
        worker index.php {
            match /slow-endpoint/* # toutes les requêtes avec le chemin /slow-endpoint/* sont gérées par ce pool de threads
            num 1 # minimum 1 thread pour les requêtes correspondant à /slow-endpoint/*
            max_threads 20 # autorise jusqu'à 20 threads pour les requêtes correspondant à /slow-endpoint/*, si nécessaire
        }
        worker index.php {
            match * # toutes les autres requêtes sont gérées séparément
            num 1 # minimum 1 thread pour les autres requêtes, même si les points d'accès lents commencent à bloquer
            max_threads 20 # autorise jusqu'à 20 threads pour les autres requêtes, si nécessaire
        }
    }
}
```

De manière générale, il est également conseillé de gérer les points d'accès très lents de manière asynchrone, en utilisant des mécanismes pertinents tels que les files d'attente de messages.
