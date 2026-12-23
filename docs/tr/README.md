# FrankenPHP: PHP için modern uygulama sunucusu

<h1 align="center"><a href="https://frankenphp.dev"><img src="../../frankenphp.png" alt="FrankenPHP" width="600"></a></h1>

FrankenPHP, [Caddy](https://caddyserver.com/) web sunucusunun üzerine inşa edilmiş PHP için modern bir uygulama sunucusudur.

FrankenPHP, çarpıcı özellikleri sayesinde PHP uygulamalarınıza süper güçler kazandırır: [_Early Hints_](https://frankenphp.dev/docs/early-hints/), [worker modu](https://frankenphp.dev/docs/worker/), [gerçek zamanlı yetenekler](https://frankenphp.dev/docs/mercure/), [sıcak yeniden yükleme](https://frankenphp.dev/docs/hot-reload/), otomatik HTTPS, HTTP/2 ve HTTP/3 desteği...

FrankenPHP herhangi bir PHP uygulaması ile çalışır ve worker modu ile resmi entegrasyonları sayesinde Laravel ve Symfony projelerinizi her zamankinden daha performanslı hale getirir.

FrankenPHP, PHP'yi `net/http` kullanarak herhangi bir uygulamaya yerleştirmek için bağımsız bir Go kütüphanesi olarak da kullanılabilir.

[_frankenphp.dev_ adresinden **daha fazlasını öğrenin**](https://frankenphp.dev) ve bu sunuma göz atın:

<a href="https://dunglas.dev/2022/10/frankenphp-the-modern-php-app-server-written-in-go/"><img src="https://dunglas.dev/wp-content/uploads/2022/10/frankenphp.png" alt="Slides" width="600"></a>

## Başlarken

### Kurulum betiği

Linux ve macOS'ta, platformunuza uygun sürümü otomatik olarak kurmak için bu satırı terminalinize kopyalayın:

```console
curl https://frankenphp.dev/install.sh | sh
```

Windows'ta, PowerShell'de şunu çalıştırın:

```powershell
irm https://frankenphp.dev/install.ps1 | iex
```

### Bağımsız binary

Linux, macOS (Apple Silicon) ve Windows için [PHP 8.5](https://www.php.net/releases/8.5/) içeren
FrankenPHP binary dosyaları sağlıyoruz.

Linux binary'leri statik olarak bağlanmıştır, bu nedenle herhangi bir bağımlılık yüklemeden her Linux dağıtımında kullanılabilir. macOS binary'leri de kendi kendine yeterlidir.
En popüler PHP eklentilerinin çoğunu içerirler.
Windows arşivleri, Windows için resmi PHP binary'sini içerir.

[FrankenPHP'yi indirin](https://github.com/php/frankenphp/releases)

En son sürümün binary dosyaları, PHP güvenlik düzeltmelerini içermek üzere her gün yeniden derlenir. [Bunların nasıl doğrulanacağına ve sabitleneceğine](https://frankenphp.dev/docs/production/#bağımsız-binary-güncellemeleri) bakın.

### rpm paketleri

Bakımcılarımız `dnf` kullanan tüm sistemler için rpm paketleri sunuyor. Kurulum için:

```console
sudo dnf install https://rpm.henderkes.com/static-php-1-0.noarch.rpm
sudo dnf module enable php-zts:static-8.5 # 8.2-8.5 mevcut
sudo dnf install frankenphp
```

**Eklenti kurulumu:** `sudo dnf install php-zts-<extension>`

Varsayılan olarak mevcut olmayan eklentiler için [PIE](https://github.com/php/pie) kullanın:

```console
sudo dnf install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### deb paketleri

Bakımcılarımız `apt` kullanan tüm sistemler için deb paketleri sunuyor. Kurulum için:

```console
VERSION=85 # 82-85 mevcut
sudo curl https://pkg.henderkes.com/api/packages/${VERSION}/debian/repository.key -o /etc/apt/keyrings/static-php${VERSION}.asc
echo "deb [signed-by=/etc/apt/keyrings/static-php${VERSION}.asc] https://pkg.henderkes.com/api/packages/${VERSION}/debian php-zts main" | sudo tee -a /etc/apt/sources.list.d/static-php${VERSION}.list
sudo apt update
sudo apt install frankenphp
```

**Eklenti kurulumu:** `sudo apt install php-zts-<extension>`

Varsayılan olarak mevcut olmayan eklentiler için [PIE](https://github.com/php/pie) kullanın:

```console
sudo apt install pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### apk paketleri

Bakımcılarımız `apk` kullanan tüm sistemler için apk paketleri sunuyor. Kurulum için:

```console
VERSION=85 # 82-85 mevcut
echo "https://pkg.henderkes.com/api/packages/${VERSION}/alpine/main/php-zts" | sudo tee -a /etc/apk/repositories
KEYFILE=$(curl -sJOw '%{filename_effective}' https://pkg.henderkes.com/api/packages/${VERSION}/alpine/key)
sudo mv ${KEYFILE} /etc/apk/keys/ &&
sudo apk update &&
sudo apk add frankenphp
```

**Eklenti kurulumu:** `sudo apk add php-zts-<extension>`

Varsayılan olarak mevcut olmayan eklentiler için [PIE](https://github.com/php/pie) kullanın:

```console
sudo apk add pie-zts
sudo pie-zts install asgrim/example-pie-extension
```

### Homebrew

FrankenPHP, macOS ve Linux için [Homebrew](https://brew.sh) paketi olarak da mevcuttur.

```console
brew install dunglas/frankenphp/frankenphp
```

**Eklenti kurulumu:** [PIE](https://github.com/php/pie) kullanın.

### Kullanım

Geçerli dizinin içeriğini sunmak için çalıştırın:

```console
frankenphp php-server
```

Komut satırı betiklerini de şu şekilde çalıştırabilirsiniz:

```console
frankenphp php-cli /path/to/your/script.php
```

deb ve rpm paketleri için systemd servisini de başlatabilirsiniz:

```console
sudo systemctl start frankenphp
```

### Docker

Alternatif olarak [Docker imajları](https://frankenphp.dev/docs/docker/) mevcuttur:

```console
docker run -v .:/app/public \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

`https://localhost` adresine gidin ve keyfini çıkarın!

> [!TIP]
>
> `https://127.0.0.1` kullanmaya çalışmayın. `https://localhost` kullanın ve kendinden imzalı sertifikayı kabul edin.
> Kullanılacak alan adını değiştirmek için [`SERVER_NAME` ortam değişkenini](config.md#ortam-değişkenleri) kullanın.

## Dokümantasyon

- [Klasik mod](https://frankenphp.dev/docs/classic/)
- [Worker modu](https://frankenphp.dev/docs/worker/)
- [Nginx/PHP-FPM'den geçiş](https://frankenphp.dev/docs/migrate/)
- [Early Hints desteği (103 HTTP durum kodu)](https://frankenphp.dev/docs/early-hints/)
- [Gerçek zamanlı](https://frankenphp.dev/docs/mercure/)
- [Günlük kaydı](https://frankenphp.dev/docs/logging/)
- [Sıcak yeniden yükleme](https://frankenphp.dev/docs/hot-reload/)
- [Büyük statik dosyaları verimli sunma](https://frankenphp.dev/docs/x-sendfile/)
- [Konfigürasyon](https://frankenphp.dev/docs/config/)
- [Go ile PHP uzantıları yazma](https://frankenphp.dev/docs/extensions/)
- [Docker imajları](https://frankenphp.dev/docs/docker/)
- [Production'a dağıtım](https://frankenphp.dev/docs/production/)
- [Performans optimizasyonu](https://frankenphp.dev/docs/performance/)
- [**Bağımsız** kendiliğinden çalıştırılabilir PHP uygulamaları oluşturma](https://frankenphp.dev/docs/embed/)
- [Statik binary'leri oluşturma](https://frankenphp.dev/docs/static/)
- [Kaynak dosyalarından derleme](https://frankenphp.dev/docs/compile/)
- [Gözlemlenebilirlik](https://frankenphp.dev/docs/observability/)
- [WordPress entegrasyonu](https://frankenphp.dev/docs/wordpress/)
- [Symfony entegrasyonu](https://frankenphp.dev/docs/symfony/)
- [Laravel entegrasyonu](https://frankenphp.dev/docs/laravel/)
- [Yii3 entegrasyonu](https://frankenphp.dev/docs/yii3/)
- [Bilinen sorunlar](https://frankenphp.dev/docs/known-issues/)
- [Demo uygulama (Symfony) ve kıyaslamalar](https://github.com/dunglas/frankenphp-demo)
- [Go kütüphanesi olarak kullanma](https://frankenphp.dev/docs/library/)
- [Go kütüphane dokümantasyonu](https://pkg.go.dev/github.com/dunglas/frankenphp)
- [Katkıda bulunma ve hata ayıklama](https://frankenphp.dev/docs/contributing/)
- [İç yapı (mimariye genel bakış)](internals.md)

## Örnekler ve iskeletler

- [Symfony](https://frankenphp.dev/docs/symfony/)
- [API Platform](https://api-platform.com/docs/symfony)
- [Laravel](https://frankenphp.dev/docs/laravel/)
- [Yii3](https://frankenphp.dev/docs/yii3/)
- [Sulu](https://sulu.io/blog/running-sulu-with-frankenphp)
- [WordPress](https://github.com/StephenMiracle/frankenwp)
- [Drupal](https://github.com/dunglas/frankenphp-drupal)
- [Joomla](https://github.com/alexandreelise/frankenphp-joomla)
- [TYPO3](https://github.com/ochorocho/franken-typo3)
- [Magento2](https://github.com/ekino/frankenphp-magento2)
- [WoltLab Suite](https://github.com/SoftCreatRMedia/frankenphp-woltlab-suite)
