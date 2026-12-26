---
title: FrankenPHP ile PHP uygulamalarını bağımsız binary dosyalarına gömme
description: Bir PHP uygulamasının (Symfony veya Laravel dahil) FrankenPHP, PHP yorumlayıcısı, PHP eklentileri ve Caddy ile birlikte kendi kendine yeten statik bir binary olarak nasıl paketleneceği.
---

# Bağımsız binary dosyaları olarak PHP uygulamaları

FrankenPHP, PHP uygulamalarının kaynak kodunu ve varlıklarını statik, kendi kendine yeten bir binary dosyaya yerleştirme yeteneğine sahiptir.

Bu özellik sayesinde PHP uygulamaları, uygulamanın kendisini, PHP yorumlayıcısını ve üretim düzeyinde bir web sunucusu olan Caddy'yi içeren bağımsız binary dosyalar olarak dağıtılabilir.

Bu özellik hakkında daha fazla bilgi almak için [Kévin tarafından SymfonyCon 2023'te yapılan sunuma](https://dunglas.dev/2023/12/php-and-symfony-apps-as-standalone-binaries/) göz atabilirsiniz.

Laravel uygulamalarını gömmek için [bu özel belge bölümünü okuyun](laravel.md#laravel-apps-as-standalone-binaries).

## Uygulamanızı hazırlama

Bağımsız binary dosyayı oluşturmadan önce uygulamanızın gömülmeye hazır olduğundan emin olun.

Örneğin muhtemelen şunları yapmak istersiniz:

- Uygulamanın üretim bağımlılıklarını yükleyin
- Otomatik yükleyiciyi (autoloader) oluşturun
- Uygulamanızın üretim modunu etkinleştirin (varsa)
- Nihai binary dosyanızın boyutunu küçültmek için `.git` veya testler gibi gerekli olmayan dosyaları çıkarın

Örneğin, bir Symfony uygulaması için aşağıdaki komutları kullanabilirsiniz:

```console
# .git/, vb. dosyalarından kurtulmak için projeyi dışa aktarın
mkdir $TMPDIR/my-prepared-app
git archive HEAD | tar -x -C $TMPDIR/my-prepared-app
cd $TMPDIR/my-prepared-app

# Uygun ortam değişkenlerini ayarlayın
echo APP_ENV=prod > .env.local
echo APP_DEBUG=0 >> .env.local

# Yer kazanmak için testleri ve diğer gereksiz dosyaları kaldırın
# Alternatif olarak, bu dosyaları .gitattributes dosyanıza export-ignore özniteliğiyle ekleyin
rm -Rf tests/

# Bağımlılıkları yükleyin
composer install --ignore-platform-reqs --no-dev -a

# .env'yi optimize edin
composer dump-env prod
```

### Yapılandırmayı özelleştirme

[Yapılandırmayı](config.md) özelleştirmek için, gömülecek uygulamanın ana dizinine
(önceki örnekte `$TMPDIR/my-prepared-app`) bir `Caddyfile` ve bir `php.ini` dosyası koyabilirsiniz.

## Linux binary'si oluşturma

Bir Linux binary çıktısı almanın en kolay yolu, sağladığımız Docker tabanlı derleyiciyi kullanmaktır.

1. Uygulamanızın deposunda `static-build.Dockerfile` adlı bir dosya oluşturun:

   ```dockerfile
   # static-build.Dockerfile
   FROM --platform=linux/amd64 dunglas/frankenphp:static-builder-gnu
   # İkili dosyayı musl-libc sistemlerinde çalıştırmayı düşünüyorsanız static-builder-musl kullanın

   # Uygulamanızı kopyalayın
   WORKDIR /go/src/app/dist/app
   COPY . .

   # Statik binary dosyasını oluşturun
   WORKDIR /go/src/app/
   RUN EMBED=dist/app/ ./build-static.sh
   ```

   > [!CAUTION]
   >
   > Bazı `.dockerignore` dosyaları (örneğin varsayılan [Symfony Docker `.dockerignore`](https://github.com/dunglas/symfony-docker/blob/main/.dockerignore))
   > `vendor/` dizinini ve `.env` dosyalarını yok sayacaktır. Derlemeden önce `.dockerignore` dosyasını ayarladığınızdan veya kaldırdığınızdan emin olun.

2. Derleyin:

   ```console
   docker build -t static-app -f static-build.Dockerfile .
   ```

3. Binary dosyasını çıkarın:

   ```console
   docker cp $(docker create --name static-app-tmp static-app):/go/src/app/dist/frankenphp-linux-x86_64 my-app ; docker rm static-app-tmp
   ```

Elde edilen binary dosyası, geçerli dizindeki `my-app` adlı dosyadır.

## Diğer işletim sistemleri için binary çıktısı alma

Docker kullanmak istemiyorsanız veya bir macOS binary dosyası oluşturmak istiyorsanız, sağladığımız kabuk betiğini kullanın:

```console
git clone https://github.com/php/frankenphp
cd frankenphp
EMBED=/path/to/your/app ./build-static.sh
```

Elde edilen binary dosyası `dist/` dizinindeki `frankenphp-<os>-<arch>` adlı dosyadır.

## Binary dosyasını kullanma

İşte bu kadar! `my-app` dosyası (veya diğer işletim sistemlerinde `dist/frankenphp-<os>-<arch>`) bağımsız uygulamanızı içerir!

Web uygulamasını başlatmak için çalıştırın:

```console
./my-app php-server
```

Uygulamanız bir [worker betiği](worker.md) içeriyorsa, worker'ı aşağıdaki gibi bir şeyle başlatın:

```console
./my-app php-server --worker public/index.php
```

HTTPS (Let's Encrypt sertifikası otomatik olarak oluşturulur), HTTP/2 ve HTTP/3'ü etkinleştirmek için kullanılacak alan adını belirtin:

```console
./my-app php-server --domain localhost
```

Ayrıca binary dosyanıza gömülü PHP CLI betiklerini de çalıştırabilirsiniz:

```console
./my-app php-cli bin/console
```

### Paylaşımlı bir makinede çalıştırma

Başlangıçta binary, uygulamayı sistemin geçici dizininde öngörülebilir ada sahip bir dizine çıkarır.
Bu dizin, `/tmp`'nin genellikle olduğu gibi paylaşımlıysa, yerel başka bir kullanıcı bu adı önce oluşturabilir ve uygulamanın başlamasını engelleyebilir.

Tüm yerel kullanıcılara güvenmiyorsanız, `TMPDIR` değişkenini (Windows'ta `TMP`), yalnızca binary'yi çalıştıran kullanıcının erişebileceği bir dizine ayarlayın:

```console
mkdir -m 700 /var/lib/my-app
TMPDIR=/var/lib/my-app ./my-app php-server
```

## PHP eklentileri

Varsayılan olarak betik, varsa projenizin `composer.json` dosyasının gerektirdiği eklentileri derler.
`composer.json` dosyası yoksa, [statik derlemeler belgesinde](static.md) açıklandığı gibi varsayılan eklentiler derlenir.

Eklentileri özelleştirmek için `PHP_EXTENSIONS` ortam değişkenini kullanın.

## Derlemeyi özelleştirme

Binary dosyasının nasıl özelleştirileceğini (eklentiler, PHP sürümü...) görmek için [statik derleme belgesini okuyun](static.md).

## Binary dosyasının dağıtılması

Linux'ta, oluşturulan ikili dosya derleme sırasında `COMPRESS=1` ortam değişkeni ayarlanarak [UPX](https://upx.github.io) ile sıkıştırılabilir.

macOS'te, göndermeden önce dosyanın boyutunu küçültmek için sıkıştırabilirsiniz.
Biz `xz` öneririz.

## Kaynak kodunu koruma

Binary, uygulamayı düz bir arşiv olarak saklar ve başlangıçta bir dizine çıkarır:
binary'ye sahip olan herkes PHP dosyalarını okuyabilir.

Uygulamayı kaynak kodu olmadan dağıtmak için, gömmeden önce bir PHP kodlayıcı ile şifreleyin.
Kodlanmış dosyalar yalnızca, bir PHP eklentisi olarak binary içine derlenmiş olan veya bir [glibc tabanlı derleme ile](static.md#glibc-based-mostly-static-build-with-dynamic-extension-support) dinamik bir eklenti olarak yüklenen kodlayıcının yükleyicisiyle çalışır.

FrankenPHP'nin yaratıcısı Kévin Dunglas tarafından yapılan ticari bir kodlayıcı olan [CaraPHPace](https://caraphpace.dev),
yükleyicisini tamamen statik derlemelere derler.
[Belgelerine göz atın](https://caraphpace.dev/docs/frankenphp#static-binaries-embedding-the-application).
