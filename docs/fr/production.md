---
title: Déployer FrankenPHP en production
description: Déployez une application PHP en production avec FrankenPHP et Docker Compose sur un serveur Linux unique, y compris TLS, reverse proxy et configurations multi-nœuds, ou nativement sous Windows.
---

# Déploiement en production

Dans ce tutoriel, nous apprendrons comment déployer une application PHP sur un serveur unique en utilisant Docker Compose.

Si vous utilisez Symfony, lisez plutôt la page de documentation "[Déployer en production](https://github.com/dunglas/symfony-docker/blob/main/docs/production.md)" du projet Symfony Docker (qui utilise FrankenPHP).

Si vous utilisez API Platform (qui utilise également FrankenPHP), référez-vous à [la documentation de déploiement du framework](https://api-platform.com/docs/deployment/).

## Préparer votre application

Tout d'abord, créez un `Dockerfile` dans le répertoire racine de votre projet PHP :

```dockerfile
FROM dunglas/frankenphp

# Assurez-vous de remplacer "your-domain-name.example.com" par votre nom de domaine
ENV SERVER_NAME=your-domain-name.example.com
# Si vous souhaitez désactiver HTTPS, utilisez cette valeur à la place :
#ENV SERVER_NAME=:80

# Si votre projet n'utilise pas le répertoire "public" comme racine web, vous pouvez le définir ici :
# ENV SERVER_ROOT=web/

# Activer les paramètres de production de PHP
RUN mv "$PHP_INI_DIR/php.ini-production" "$PHP_INI_DIR/php.ini"

# Copiez les fichiers PHP de votre projet dans le répertoire public
COPY . /app/public
# Si vous utilisez Symfony ou Laravel, vous devez copier l'intégralité du projet à la place :
#COPY . /app
```

Consultez "[Construire une image Docker personnalisée](docker.md)" pour plus de détails et d'options,
et pour apprendre à personnaliser la configuration, installer des extensions PHP et des modules Caddy.

Si votre projet utilise Composer, assurez-vous de l'inclure dans l'image Docker et d'installer vos dépendances.

Ensuite, ajoutez un fichier `compose.yaml` :

```yaml
# compose.yaml
services:
  php:
    image: dunglas/frankenphp
    restart: always
    ports:
      - "80:80" # HTTP
      - "443:443" # HTTPS
      - "443:443/udp" # HTTP/3
    volumes:
      - caddy_data:/data
      - caddy_config:/config

# Volumes nécessaires pour les certificats et la configuration de Caddy
volumes:
  caddy_data:
  caddy_config:
```

> [!NOTE]
>
> Les exemples précédents sont destinés à une utilisation en production.
> En développement, vous pourriez vouloir utiliser un volume, une configuration PHP différente et une valeur différente pour la variable d'environnement `SERVER_NAME`.
>
> Jetez un œil au projet [Symfony Docker](https://github.com/dunglas/symfony-docker)
> (qui utilise FrankenPHP) pour un exemple plus avancé utilisant des images multi-étapes,
> Composer, des extensions PHP supplémentaires, etc.

Pour finir, si vous utilisez Git, commitez ces fichiers et poussez-les.

## Préparer un serveur

Pour déployer votre application en production, vous avez besoin d'un serveur.
Dans ce tutoriel, nous utiliserons une machine virtuelle fournie par DigitalOcean, mais n'importe quel serveur Linux peut fonctionner.
Si vous avez déjà un serveur Linux avec Docker installé, vous pouvez passer directement à [Configurer un nom de domaine](#configurer-un-nom-de-domaine).

Sinon, utilisez [ce lien affilié DigitalOcean](https://m.do.co/c/5d8aabe3ab80) pour obtenir 200 $ de crédit gratuit, créez un compte, puis cliquez sur "Créer un Droplet".
Ensuite, cliquez sur l'onglet "Marketplace" sous la section "Choisir une image" et recherchez l'application nommée "Docker".
Cela provisionnera un serveur Ubuntu avec les dernières versions de Docker et Docker Compose déjà installées !

Pour des fins de test, les plans les moins chers seront suffisants.
Pour une utilisation en production réelle, vous voudrez probablement choisir un plan dans la section "general purpose" pour répondre à vos besoins.

![Déployer FrankenPHP sur DigitalOcean avec Docker](../digitalocean-droplet.png)

Vous pouvez conserver les paramètres par défaut pour les autres paramètres, ou les ajuster selon vos besoins.
N'oubliez pas d'ajouter votre clé SSH ou de créer un mot de passe puis appuyez sur le bouton "Finalize and create".

Ensuite, attendez quelques secondes pendant que votre Droplet est en cours de provisionnement.
Lorsque votre Droplet est prêt, utilisez SSH pour vous connecter :

```console
ssh root@<droplet-ip>
```

## Configurer un nom de domaine

Dans la plupart des cas, vous souhaiterez associer un nom de domaine à votre site.
Si vous ne possédez pas encore de nom de domaine, vous devrez en acheter un via un registraire.

Ensuite, créez un enregistrement DNS de type `A` pour votre nom de domaine pointant vers l'adresse IP de votre serveur :

```dns
your-domain-name.example.com.  IN  A     207.154.233.113
```

Exemple avec le service DigitalOcean Domains ("Networking" > "Domains") :

![Configurer les DNS sur DigitalOcean](../digitalocean-dns.png)

> [!NOTE]
>
> Let's Encrypt, le service utilisé par défaut par FrankenPHP pour générer automatiquement un certificat TLS, ne prend pas en charge l'utilisation d'adresses IP nues. L'utilisation d'un nom de domaine est obligatoire pour utiliser Let's Encrypt.

## Déployer FrankenPHP avec Docker Compose

Copiez votre projet sur le serveur en utilisant `git clone`, `scp`, ou tout autre outil qui pourrait répondre à votre besoin.
Si vous utilisez GitHub, vous voudrez peut-être utiliser [une clé de déploiement](https://docs.github.com/en/free-pro-team@latest/developers/overview/managing-deploy-keys#deploy-keys).
Les clés de déploiement sont également [prises en charge par GitLab](https://docs.gitlab.com/ee/user/project/deploy_keys/).

Exemple avec Git :

```console
git clone git@github.com:<username>/<project-name>.git
```

Accédez au répertoire contenant votre projet (`<project-name>`), et démarrez l'application en mode production :

```console
docker compose up --wait
```

Votre serveur est opérationnel, et un certificat HTTPS a été automatiquement généré pour vous.
Rendez-vous sur `https://your-domain-name.example.com` !

> [!CAUTION]
>
> Docker peut avoir une couche de cache, assurez-vous d'avoir le bon build pour chaque déploiement ou reconstruisez votre projet avec l'option `--no-cache` pour éviter les problèmes de cache.

## Exécuter derrière un reverse proxy

Si FrankenPHP est exécuté derrière un reverse proxy ou un load-balancer (par exemple, Nginx, AWS ELB, Google Cloud LB),
vous devez configurer l'[option globale `trusted_proxies`](https://caddyserver.com/docs/caddyfile/options#trusted-proxies) dans votre Caddyfile
afin que Caddy fasse confiance aux en-têtes `X-Forwarded-*` entrants :

```caddyfile
{
	servers {
		trusted_proxies static <your-IPs>
	}
}
```

Remplacez `<your-IPs>` par les plages d'adresses IP réelles de votre proxy si nécessaire.

De plus, votre framework PHP doit également être configuré pour faire confiance au proxy.
Par exemple, définissez la [variable d'environnement `TRUSTED_PROXIES`](https://symfony.com/doc/current/deployment/proxies.html) pour Symfony,
ou le [middleware `trustedproxies`](https://laravel.com/docs/requests#configuring-trusted-proxies) pour Laravel.

Sans ces deux configurations, les en-têtes tels que `X-Forwarded-For` et `X-Forwarded-Proto` seront ignorés,
ce qui peut entraîner des problèmes tels qu'une détection HTTPS incorrecte ou des adresses IP client erronées.

## Déploiement sur plusieurs nœuds

Si vous souhaitez déployer votre application sur un cluster de machines, vous pouvez utiliser [Docker Swarm](https://docs.docker.com/engine/swarm/stack-deploy/), qui est compatible avec les fichiers Compose fournis.
Pour un déploiement sur Kubernetes, jetez un œil au [Helm chart fourni avec API Platform](https://api-platform.com/docs/deployment/kubernetes/), qui utilise FrankenPHP.

## Déploiement sur macOS

FrankenPHP fonctionne aussi nativement sur macOS.

Installez-le avec [Homebrew](https://brew.sh) :

```console
brew install dunglas/frankenphp/frankenphp
```

Pour exécuter FrankenPHP en arrière-plan et le démarrer automatiquement au démarrage du système, utilisez [`brew services`](https://github.com/Homebrew/homebrew-services) :

```console
brew services start dunglas/frankenphp/frankenphp
```

Le service exécute FrankenPHP avec le fichier de configuration situé dans `$(brew --prefix)/etc/Caddyfile`.

## Déploiement sous Windows

FrankenPHP fonctionne nativement sous Windows, avec une prise en charge complète du [mode worker](worker.md) et du [rechargement à chaud](hot-reload.md).

Pour l'installer, exécutez ceci dans PowerShell :

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

Vous pouvez également [télécharger l'archive Windows depuis la page des releases](https://github.com/php/frankenphp/releases).
Elle contient l'exécutable FrankenPHP ainsi que le binaire PHP officiel pour Windows.

Pour exécuter FrankenPHP en arrière-plan et le démarrer automatiquement au démarrage du système, enregistrez-le comme service Windows.
Comme [le recommande la documentation de Caddy](https://caddyserver.com/docs/running#windows-service), utilisez [WinSW](https://github.com/winsw/winsw) :

1. Téléchargez [la dernière version de WinSW](https://github.com/winsw/winsw/releases) sous le nom `frankenphp-service.exe` dans le répertoire contenant `frankenphp.exe`
2. Dans le même répertoire, créez un fichier `frankenphp-service.xml` :

   ```xml
   <service>
     <id>frankenphp</id>
     <name>FrankenPHP</name>
     <description>The modern PHP app server (https://frankenphp.dev)</description>
     <executable>%BASE%\frankenphp.exe</executable>
     <arguments>run --config %BASE%\Caddyfile</arguments>
     <log mode="roll-by-time">
       <pattern>yyyy-MM-dd</pattern>
     </log>
   </service>
   ```

3. Installez et démarrez le service :

   ```powershell
   .\frankenphp-service.exe install
   .\frankenphp-service.exe start
   ```

Les services Windows ne peuvent pas être rechargés. Pour appliquer les changements de configuration en douceur, sans redémarrer le service, exécutez :

```powershell
.\frankenphp.exe reload --config Caddyfile
```

## Mises à jour des binaires autonomes

Pour livrer les correctifs de sécurité de PHP et des bibliothèques sans attendre une nouvelle version de FrankenPHP, les binaires attachés à la dernière version sont recompilés chaque jour
(à minuit UTC pour Linux et macOS, à 8 h UTC pour Windows) et remplacent les précédents sous le même nom.
Leurs sommes de contrôle changent donc d'un jour à l'autre. Les binaires attachés aux versions plus anciennes ne sont pas recompilés.

Pour savoir quelle version de PHP un binaire contient, exécutez :

```console
frankenphp version
```

Chaque binaire est signé avec une [attestation d'artefact GitHub](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations).
Pour vérifier qu'un binaire a été construit par la CI de FrankenPHP, quel que soit le jour de son téléchargement, utilisez la [CLI GitHub](https://cli.github.com) :

```console
gh attestation verify frankenphp-linux-x86_64 --repo php/frankenphp
```

Si vos déploiements nécessitent un binaire reproductible à l'octet près (par exemple, pour épingler sa somme de contrôle), ne le téléchargez pas depuis la page des releases au moment du déploiement.
Stockez plutôt une copie vérifiée dans votre propre dépôt d'artefacts, ou utilisez [les images Docker](docker.md) épinglées par digest (`dunglas/frankenphp@sha256:...`).
