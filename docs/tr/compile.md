---
title: FrankenPHP'yi libphp.so ile kaynak kodundan derleyin
description: PHP'yi xcaddy veya go build aracılığıyla paylaşılan bir kütüphane olarak bağlayarak Linux, macOS, FreeBSD ve Windows'ta FrankenPHP'yi kaynak kodundan derleyin ve özel Caddy modülleri ile eklentileri ekleyin.
---

# Kaynak kodlardan derleme

Bu belge, PHP'yi paylaşılan bir kütüphane olarak yükleyecek bir FrankenPHP ikili dosyası (binary) oluşturmayı açıklar.
Önerilen yöntem budur.

Alternatif olarak, [tamamen ve çoğunlukla statik derlemeler](static.md) de oluşturulabilir.

> [!NOTE]
>
> FrankenPHP'yi Windows üzerinde derlemek için, [katkıda bulunma belgelerinin Windows Geliştirme bölümünü](https://frankenphp.dev/docs/contributing/#windows-development) takip edin.

## PHP'yi yükleyin

FrankenPHP, PHP 8.2 ve üzeri ile uyumludur.

Yalnızca [PHP projesi tarafından desteklenen PHP sürümleri](https://www.php.net/supported-versions.php) ve yalnızca bunların en son yama sürümü desteklenir: PHP, yeni yama sürümlerinde hata ve güvenlik düzeltmeleri sunar.

### Homebrew ile (Linux ve Mac)

FrankenPHP ile uyumlu bir libphp sürümü yüklemenin en kolay yolu, [Homebrew PHP](https://github.com/shivammathur/homebrew-php) tarafından sağlanan ZTS paketlerini kullanmaktır.

İlk olarak, henüz yapılmadıysa [Homebrew](https://brew.sh)'u yükleyin.

Ardından, PHP'nin ZTS varyantını, Brotli'yi (isteğe bağlı, sıkıştırma desteği için) ve watcher'ı (isteğe bağlı, dosya değişikliği tespiti için) yükleyin:

```console
brew install shivammathur/php/php-zts brotli watcher
brew link --overwrite --force shivammathur/php/php-zts
```

### PHP'yi derleyerek

Alternatif olarak, aşağıdaki adımları izleyerek FrankenPHP'nin ihtiyaç duyduğu seçeneklerle PHP'yi kaynak kodundan derleyebilirsiniz.

İlk olarak, [PHP kaynak kodlarını edinin](https://www.php.net/downloads.php) ve bunları çıkarın:

```console
tar xf php-*
cd php-*/
```

Ardından, platformunuz için gereken seçeneklerle `configure` betiğini çalıştırın.
Aşağıdaki `./configure` bayrakları zorunludur, ancak örneğin eklentileri veya ek özellikleri derlemek için başka bayraklar da ekleyebilirsiniz.

#### Linux ve FreeBSD

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --enable-zend-max-execution-timers
```

#### Mac

Gerekli ve isteğe bağlı bağımlılıkları yüklemek için [Homebrew](https://brew.sh/) paket yöneticisini kullanın:

```console
brew install libiconv bison brotli re2c pkg-config watcher
echo 'export PATH="/opt/homebrew/opt/bison/bin:$PATH"' >> ~/.zshrc
```

Ardından configure betiğini çalıştırın:

```console
./configure \
    --enable-embed \
    --enable-zts \
    --disable-zend-signals \
    --with-iconv=/opt/homebrew/opt/libiconv/
```

#### PHP'yi derleyin

Son olarak, PHP'yi derleyin ve kurun:

```console
make -j"$(getconf _NPROCESSORS_ONLN)"
sudo make install
```

## İsteğe bağlı bağımlılıkları yükleyin

Bazı FrankenPHP özellikleri, yüklenmesi gereken isteğe bağlı sistem bağımlılıklarına dayanır.
Alternatif olarak, bu özellikler Go derleyicisine derleme etiketleri (build tags) geçilerek devre dışı bırakılabilir.

| Özellik                         | Bağımlılık                                                                                                   | Devre dışı bırakma derleme etiketi |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------ | ---------------------------------- |
| Brotli sıkıştırma               | [Brotli](https://github.com/google/brotli)                                                                   | nobrotli                           |
| Dosya değişiminde işçileri yeniden başlatma | [Watcher C](https://github.com/e-dant/watcher/tree/release/watcher-c)                                        | nowatcher                          |
| [Mercure](mercure.md)           | [Mercure Go kütüphanesi](https://pkg.go.dev/github.com/dunglas/mercure) (otomatik olarak yüklenir, AGPL lisanslıdır) | nomercure                          |

## Go uygulamasını derleyin

Artık son ikili dosyayı oluşturabilirsiniz.

### xcaddy kullanarak

Önerilen yöntem, FrankenPHP'yi derlemek için [xcaddy](https://github.com/caddyserver/xcaddy) kullanmaktır.
`xcaddy` ayrıca [özel Caddy modülleri](https://caddyserver.com/docs/modules/) ve FrankenPHP eklentileri eklemeyi kolaylaştırır:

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
    # Ek Caddy modüllerini ve FrankenPHP eklentilerini buraya ekleyin
    # isteğe bağlı olarak, kendi frankenphp kaynak kodunuzdan derlemek isterseniz:
    # --with github.com/dunglas/frankenphp=$(pwd) \
    # --with github.com/dunglas/frankenphp/caddy=$(pwd)/caddy

```

Brotli olmadan derlemek için, `XCADDY_GO_BUILD_FLAGS` içine `nobrotli` ekleyin ve yukarıdaki komuttan `--with github.com/dunglas/caddy-cbrotli` ifadesini kaldırın.
Derleme etiketi FrankenPHP'nin Brotli desteğini devre dışı bırakır, ancak açıkça dahil edilen Caddy modüllerini kaldırmaz.
`caddy-cbrotli` modülünü tutmak, `nobrotli` ile bile Brotli kütüphanesini gerektirir.

> [!TIP]
>
> Eğer musl libc (Alpine Linux'ta varsayılan) ve Symfony kullanıyorsanız,
> varsayılan yığın (stack) boyutunu artırmanız gerekebilir.
> Aksi takdirde, `PHP Fatal error: Maximum call stack size of 83360 bytes reached during compilation. Try splitting expression` gibi hatalar alabilirsiniz.
>
> Bunu yapmak için, `XCADDY_GO_BUILD_FLAGS` ortam değişkenini şu şekilde değiştirin:
> `XCADDY_GO_BUILD_FLAGS=$'-ldflags "-w -s -extldflags \'-Wl,-z,stack-size=0x80000\'"'`
> (yığın boyutu değerini uygulamanızın ihtiyaçlarına göre değiştirin).

### xcaddy olmadan

Alternatif olarak, doğrudan `go` komutunu kullanarak `xcaddy` olmadan FrankenPHP derlemek mümkündür:

```console
curl -L https://github.com/php/frankenphp/archive/refs/heads/main.tar.gz | tar xz
cd frankenphp-main/caddy/frankenphp
CGO_CFLAGS=$(php-config --includes) CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)" go build -tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
```

Brotli olmadan derlemek için, yukarıdaki `-tags` listesine `nobrotli` ekleyin.
Bu aynı zamanda paketlenmiş komut tarafından içe aktarılan Brotli Caddy modülünü de hariç tutar, böylece Brotli kütüphanesi gerekmez.
