---
title: FrankenPHP'yi production ortamına dağıtma
description: Bir PHP uygulamasını FrankenPHP ve Docker Compose ile tek bir Linux sunucusunda TLS, ters proxy ve çok düğümlü kurulumlar dahil olmak üzere veya Windows üzerinde yerel olarak production ortamına dağıtın.
---

# Production ortamına dağıtım

Bu eğitimde, Docker Compose kullanarak bir PHP uygulamasını tek bir sunucuya nasıl dağıtacağımızı öğreneceğiz.

Symfony kullanıyorsanız, Symfony Docker projesinin (FrankenPHP kullanan) "[Production ortamına dağıtım](https://github.com/dunglas/symfony-docker/blob/main/docs/production.md)" dokümanını okumanızı tercih ederiz.

API Platform (FrankenPHP de kullanır) kullanıyorsanız, [çerçevenin dağıtım dokümanına](https://api-platform.com/docs/deployment/) başvurabilirsiniz.

## Uygulamanızı hazırlama

İlk olarak, PHP projenizin kök dizininde bir `Dockerfile` oluşturun:

```dockerfile
FROM dunglas/frankenphp

# "your-domain-name.example.com" yerine kendi alan adınızı yazdığınızdan emin olun
ENV SERVER_NAME=your-domain-name.example.com
# HTTPS'yi devre dışı bırakmak istiyorsanız, bunun yerine bu değeri kullanın:
#ENV SERVER_NAME=:80

# Projeniz "public" dizinini web kökü olarak kullanmıyorsa, burada ayarlayabilirsiniz:
# ENV SERVER_ROOT=web/

# PHP production ayarlarını etkinleştirin
RUN mv "$PHP_INI_DIR/php.ini-production" "$PHP_INI_DIR/php.ini"

# Projenizin PHP dosyalarını public dizinine kopyalayın
COPY . /app/public
# Symfony veya Laravel kullanıyorsanız, bunun yerine tüm projeyi kopyalamanız gerekir:
#COPY . /app
```

Daha fazla ayrıntı ve seçenek için "[Özel Docker imajı oluşturma](docker.md)" bölümüne bakın,
ve yapılandırmayı nasıl özelleştireceğinizi, PHP eklentilerini ve Caddy modüllerini nasıl kuracağınızı öğrenin.

Projeniz Composer kullanıyorsa,
Docker imajına dahil etmeyi ve bağımlılıklarınızı kurmayı unutmayın.

Ardından, bir `compose.yaml` dosyası ekleyin:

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

# Caddy sertifikaları ve yapılandırması için gereken volume'ler
volumes:
  caddy_data:
  caddy_config:
```

> [!NOTE]
>
> Önceki örnekler production kullanımı için tasarlanmıştır.
> Geliştirme aşamasında, bir volume, farklı bir PHP yapılandırması ve `SERVER_NAME` ortam değişkeni için farklı bir değer kullanmak isteyebilirsiniz.
>
> FrankenPHP kullanan [Symfony Docker](https://github.com/dunglas/symfony-docker) projesine, çok aşamalı imajlar, Composer, ek PHP eklentileri vb. kullanan daha gelişmiş bir örnek için göz atabilirsiniz.

Son olarak, eğer Git kullanıyorsanız, bu dosyaları commit edin ve push edin.

## Sunucu hazırlama

Uygulamanızı production ortamına dağıtmak için bir sunucuya ihtiyacınız vardır.
Bu eğitimde, DigitalOcean tarafından sağlanan bir sanal makine kullanacağız, ancak herhangi bir Linux sunucusu çalışabilir.
Docker yüklü bir Linux sunucunuz varsa, doğrudan [Alan adı yapılandırma bölümüne](#alan-adı-yapılandırma) geçebilirsiniz.

Aksi takdirde, 200 $ ücretsiz kredi almak için [bu DigitalOcean ortaklık bağlantısını](https://m.do.co/c/5d8aabe3ab80) kullanın, bir hesap oluşturun ve ardından "Create a Droplet" seçeneğine tıklayın.
Ardından, "Bir imaj seçin" bölümünün altındaki "Marketplace" sekmesine tıklayın ve "Docker" adlı uygulamayı bulun.
Bu, Docker ve Docker Compose'un en son sürümlerinin zaten yüklü olduğu bir Ubuntu sunucusu sağlayacaktır!

Test amaçlı kullanım için en ucuz planlar yeterli olacaktır.
Gerçek production kullanımı için, muhtemelen ihtiyaçlarınıza uyacak şekilde "genel amaçlı" bölümünden bir plan seçmek isteyeceksiniz.

![FrankenPHP'yi Docker ile DigitalOcean'a Dağıtma](../digitalocean-droplet.png)

Diğer ayarlar için varsayılanları koruyabilir veya ihtiyaçlarınıza göre değiştirebilirsiniz.
SSH anahtarınızı eklemeyi veya bir parola oluşturmayı unutmayın, ardından "Finalize and create" düğmesine tıklayın.

Ardından, Droplet'iniz hazırlanırken birkaç saniye bekleyin.
Droplet'iniz hazır olduğunda, bağlanmak için SSH kullanın:

```console
ssh root@<droplet-ip>
```

## Alan adı yapılandırma

Çoğu durumda sitenizle bir alan adını ilişkilendirmek isteyeceksiniz.
Henüz bir alan adınız yoksa, bir kayıt şirketi aracılığıyla bir alan adı satın almanız gerekir.

Daha sonra alan adınız için sunucunuzun IP adresini işaret eden `A` türünde bir DNS kaydı oluşturun:

```dns
your-domain-name.example.com.  IN  A     207.154.233.113
```

DigitalOcean Alan Adları hizmetiyle ilgili örnek ("Networking" > "Domains"):

![DigitalOcean'da DNS Yapılandırma](../digitalocean-dns.png)

> [!NOTE]
>
> FrankenPHP tarafından varsayılan olarak otomatik olarak TLS sertifikası oluşturmak için kullanılan hizmet olan Let's Encrypt, yalın IP adreslerinin kullanılmasını desteklemez. Let's Encrypt'i kullanmak için bir alan adı kullanmak zorunludur.

## FrankenPHP'yi Docker Compose ile dağıtma

Projenizi `git clone`, `scp` veya ihtiyacınıza uygun başka bir araç kullanarak sunucuya kopyalayın.
GitHub kullanıyorsanız [bir dağıtım anahtarı](https://docs.github.com/en/free-pro-team@latest/developers/overview/managing-deploy-keys#deploy-keys) kullanmak isteyebilirsiniz.
Dağıtım anahtarları ayrıca [GitLab tarafından desteklenir](https://docs.gitlab.com/ee/user/project/deploy_keys/).

Git ile örnek:

```console
git clone git@github.com:<username>/<project-name>.git
```

Projenizi içeren dizine gidin (`<project-name>`) ve uygulamayı production modunda başlatın:

```console
docker compose up --wait
```

Sunucunuz aktif ve çalışıyor, ve sizin için otomatik olarak bir HTTPS sertifikası oluşturulmuştur.
`https://your-domain-name.example.com` adresine gidin ve keyfini çıkarın!

> [!CAUTION]
>
> Docker bir önbellek katmanına sahip olabilir, her dağıtım için doğru derlemeye sahip olduğunuzdan emin olun veya önbellek sorununu önlemek için projenizi `--no-cache` seçeneği ile yeniden oluşturun.

## Ters proxy arkasında çalıştırma

FrankenPHP bir ters proxy veya yük dengeleyicinin (örn. Nginx, AWS ELB, Google Cloud LB) arkasında çalışıyorsa,
Caddy'nin gelen `X-Forwarded-*` başlıklarına güvenmesini sağlamak için Caddyfile dosyanızdaki [`trusted_proxies` genel seçeneğini](https://caddyserver.com/docs/caddyfile/options#trusted-proxies) yapılandırmanız gerekir:

```caddyfile
{
	servers {
		trusted_proxies static <your-IPs>
	}
}
```

Gerektiğinde `<your-IPs>` değerini proxy'nizin gerçek IP aralıklarıyla değiştirin.

Ek olarak, PHP çerçeveniz de proxy'ye güvenecek şekilde yapılandırılmalıdır.
Örneğin, Symfony için [`TRUSTED_PROXIES` ortam değişkenini](https://symfony.com/doc/current/deployment/proxies.html) ayarlayın,
veya Laravel için [`trustedproxies` ara yazılımını](https://laravel.com/docs/requests#configuring-trusted-proxies) kullanın.

Her iki yapılandırma birden yapılmazsa, `X-Forwarded-For` ve `X-Forwarded-Proto` gibi başlıklar göz ardı edilecek,
bu da yanlış HTTPS algılaması veya hatalı istemci IP adresleri gibi sorunlara neden olabilir.

## Birden fazla düğümde dağıtım

Uygulamanızı bir makine kümesine dağıtmak istiyorsanız, sağlanan Compose dosyalarıyla uyumlu olan [Docker Swarm](https://docs.docker.com/engine/swarm/stack-deploy/) kullanabilirsiniz.
Kubernetes üzerinde dağıtım yapmak için FrankenPHP kullanan [API Platform ile sağlanan Helm chart'ını](https://api-platform.com/docs/deployment/kubernetes/) inceleyebilirsiniz.

## macOS üzerinde dağıtım

FrankenPHP macOS üzerinde de yerel olarak çalışır.

[Homebrew](https://brew.sh) ile kurun:

```console
brew install dunglas/frankenphp/frankenphp
```

FrankenPHP'yi arka planda çalıştırmak ve açılışta otomatik olarak başlatmak için [`brew services`](https://github.com/Homebrew/homebrew-services) kullanın:

```console
brew services start dunglas/frankenphp/frankenphp
```

Servis, FrankenPHP'yi `$(brew --prefix)/etc/Caddyfile` konumundaki yapılandırma dosyasıyla çalıştırır.

## Windows üzerinde dağıtım

FrankenPHP, [worker modu](worker.md) ve [sıcak yeniden yükleme](hot-reload.md) için tam destekle Windows üzerinde yerel olarak çalışır.

Kurmak için PowerShell'de şunu çalıştırın:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

Alternatif olarak, [Windows arşivini sürümler sayfasından indirin](https://github.com/php/frankenphp/releases).
Arşiv, FrankenPHP çalıştırılabilir dosyasının yanı sıra Windows için resmi PHP binary'sini de içerir.

FrankenPHP'yi arka planda çalıştırmak ve açılışta otomatik olarak başlatmak için onu bir Windows servisi olarak kaydedin.
[Caddy belgelerinin önerdiği](https://caddyserver.com/docs/running#windows-service) gibi [WinSW](https://github.com/winsw/winsw) kullanın:

1. [WinSW'nin en son sürümünü](https://github.com/winsw/winsw/releases), `frankenphp.exe` dosyasının bulunduğu dizine `frankenphp-service.exe` adıyla indirin
2. Aynı dizinde bir `frankenphp-service.xml` dosyası oluşturun:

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

3. Servisi kurun ve başlatın:

   ```powershell
   .\frankenphp-service.exe install
   .\frankenphp-service.exe start
   ```

Windows servisleri yeniden yüklenemez (reload). Yapılandırma değişikliklerini servisi yeniden başlatmadan, kesintisiz olarak uygulamak için şunu çalıştırın:

```powershell
.\frankenphp.exe reload --config Caddyfile
```

## Bağımsız binary güncellemeleri

PHP ve kütüphane güvenlik düzeltmelerini yeni bir FrankenPHP sürümünü beklemeden sunmak için, en son sürüme eklenen binary dosyaları her gün yeniden derlenir
(Linux ve macOS için UTC gece yarısı, Windows için UTC 08.00) ve aynı adla öncekilerin yerini alır.
Bu nedenle sağlama toplamları (checksum) bir günden diğerine değişir. Daha eski sürümlere eklenen binary dosyaları yeniden derlenmez.

Bir binary dosyasının hangi PHP sürümünü içerdiğini öğrenmek için şunu çalıştırın:

```console
frankenphp version
```

Her binary bir [GitHub artifact attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations) ile imzalanır.
Hangi gün indirilmiş olursa olsun, bir binary dosyasının FrankenPHP CI tarafından derlendiğini doğrulamak için [GitHub CLI](https://cli.github.com) kullanın:

```console
gh attestation verify frankenphp-linux-x86_64 --repo php/frankenphp
```

Dağıtımlarınız bayt bayt yeniden üretilebilir bir binary gerektiriyorsa (örneğin sağlama toplamını sabitlemek için), onu dağıtım sırasında sürümler sayfasından indirmeyin.
Bunun yerine doğrulanmış bir kopyayı kendi artifact deponuzda saklayın veya özetiyle (digest) sabitlenmiş [Docker imajlarını](docker.md) kullanın (`dunglas/frankenphp@sha256:...`).
