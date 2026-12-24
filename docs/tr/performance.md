---
title: FrankenPHP performans ayarlama kılavuzu
description: "FrankenPHP'yi daha yüksek aktarım hızı ve daha düşük gecikme için ayarlayın: iş parçacığı sayısı, işçi modu, glibc ve musl karşılaştırması, Go çalışma zamanı, OPcache, JIT ve Caddyfile seçenekleri."
---

# Performans

Varsayılan olarak, FrankenPHP performans ve kullanım kolaylığı arasında iyi bir denge sunmaya çalışır.
Ancak, uygun bir yapılandırma kullanılarak performansı önemli ölçüde artırmak mümkündür.

## FrankenPHP iş parçacıklarını ve işçilerini ayarlama

Varsayılan olarak, FrankenPHP mevcut CPU çekirdeği sayısının 2 katı kadar iş parçacığı ve işçi (işçi modunda) başlatır.

Uygun değerler, uygulamanızın nasıl yazıldığına, ne yaptığına ve donanımınıza büyük ölçüde bağlıdır.
Bu değerleri değiştirmenizi şiddetle tavsiye ederiz. En iyi sistem kararlılığı için, `max_threads` x `memory_limit` < `available_memory` olması önerilir, çünkü `max_threads` işlemin çalıştırdığı her iş parçacığını sınırlandırır.

Doğru değerleri bulmak için gerçek trafiği simüle eden yük testleri yapmak en iyisidir.
[k6](https://k6.io) ve [Gatling](https://gatling.io) bunun için iyi araçlardır.

İş parçacığı sayısını yapılandırmak için küresel `frankenphp` yönergesinin `num_threads` seçeneğini kullanın.

İşçi sayısını değiştirmek için `frankenphp` yönergesinin `worker` bölümünün `num` seçeneğini kullanın.

`num_threads`, hiçbir işçinin hizmet vermediği istekleri sunan iş parçacıklarını sayar ve bir işçinin başlattığı iş parçacıkları bunun üzerine eklenir; bu nedenle bir işçiye daha fazla iş parçacığı vermek asla sitenin geri kalanından kapasite çalmaz. `max_threads` ise işçiler dahil tüm süreci sınırlandırır; `auto` bellek sezgisinin sınırladığı şey budur. Başlangıç günlüğü bunların toplamını `total_threads` ve `worker_threads` olarak raporlar.

### `max_threads`

Trafiğinizin neye benzeyeceğini tam olarak bilmek her zaman daha iyi olsa da, gerçek dünya uygulamaları daha
tahmin edilemez olma eğilimindedir. `max_threads` [yapılandırması](config.md#caddyfile-yapılandırması), FrankenPHP'nin çalışma zamanında belirtilen sınıra kadar ek iş parçacıkları otomatik olarak oluşturmasına olanak tanır.
`max_threads`, trafiğinizi yönetmek için kaç iş parçacığına ihtiyacınız olduğunu anlamanıza yardımcı olabilir ve sunucuyu gecikme artışlarına karşı daha dirençli hale getirebilir.
Eğer `auto` olarak ayarlanırsa, sınır, kullanılabilir belleğin `php.ini` dosyanızdaki `memory_limit` değerine bölünmesiyle tahmin edilecektir.
Mevcut bellek, Go çalışma zamanının bellek sınırı ile sınırlandırılmış sistem belleğidir: `frankenphp run` ve `frankenphp php-server`
bunu konteynerin bellek sınırının, sınır yoksa sistem belleğinin %90'ına ayarlar (`AUTOMEMLIMIT` bu oranı değiştirir),
ve `GOMEMLIMIT` bunu açıkça belirler. Linux dışında `GOMEMLIMIT` olmadan olduğu gibi bunu yapamıyorsa,
`auto` bunun yerine varsayılan olarak başlangıçta başlatılan iş parçacığı sayısının iki katını kullanır. `auto`'nun ihtiyaç duyulan iş parçacığı sayısını büyük ölçüde küçümseyebileceğini unutmayın.
`max_threads`, PHP-FPM'nin [pm.max_children](https://www.php.net/manual/install.fpm.configuration.php#pm.max-children) seçeneğine benzerdir. Temel fark, FrankenPHP'nin süreçler yerine iş parçacıkları kullanması ve gerektiğinde bunları farklı işçi komut dosyaları ve 'klasik mod' arasında otomatik olarak dağıtmasıdır.

## Daha yüksek aktarım hızı için işçi modu

[FrankenPHP işçi modunu](worker.md) etkinleştirmek performansı önemli ölçüde artırır,
ancak uygulamanızın bu modla uyumlu olacak şekilde uyarlanması gerekir:
bir işçi komut dosyası oluşturmanız ve uygulamanın bellek sızdırmadığından emin olmanız gerekir.

## Üretimde musl kullanmaktan kaçının: glibc derlemelerini tercih edin

Resmi Docker imajlarının Alpine Linux varyantı ve sağladığımız varsayılan ikili dosyalar [musl libc](https://musl.libc.org) kullanmaktadır.

PHP'nin, geleneksel GNU kitaplığı yerine bu alternatif C kitaplığını kullandığında, özellikle de FrankenPHP için gerekli olan ZTS modunda (iş parçacığı güvenli) derlendiğinde [daha yavaş olduğu](https://gitlab.alpinelinux.org/alpine/aports/-/issues/14381) bilinmektedir. Fark, yoğun iş parçacıklı bir ortamda önemli olabilir.

Ayrıca, [bazı hatalar yalnızca musl kullanıldığında ortaya çıkar](https://github.com/php/php-src/issues?q=sort%3Aupdated-desc+is%3Aissue+is%3Aopen+label%3ABug+musl).

Üretim ortamlarında, glibc'ye bağlanmış ve uygun bir optimizasyon seviyesiyle derlenmiş FrankenPHP kullanmanızı öneririz.

Bu, Debian Docker imajlarını kullanarak, [bakımcılarımızın .deb, .rpm veya .apk paketlerini](https://pkgs.henderkes.com) kullanarak veya [FrankenPHP'yi kaynak koddan derleyerek](compile.md) başarılabilir.

Daha yalın veya daha güvenli konteynerler için Alpine yerine [güçlendirilmiş bir Debian imajı](docker.md#docker-imajlarını-sertleştirme) kullanmayı düşünebilirsiniz.

## FrankenPHP için Go çalışma zamanı yapılandırması

FrankenPHP Go ile yazılmıştır.

Genel olarak, Go çalışma zamanı özel bir yapılandırma gerektirmez, ancak belirli durumlarda,
özel yapılandırma performansı artırır.

Muhtemelen `GODEBUG` ortam değişkenini `cgocheck=0` olarak ayarlamak isteyeceksiniz (FrankenPHP Docker imajlarındaki varsayılan değer).

FrankenPHP'yi konteynerlerde (Docker, Kubernetes, LXC...) çalıştırıyorsanız ve konteynerler için bellek sınırlandırılmışsa,
`GOMEMLIMIT` ortam değişkenini mevcut bellek miktarına ayarlayın.

Daha fazla ayrıntı için, çalışma zamanından en iyi şekilde yararlanmak üzere [Go çalışma zamanı ortam değişkenleri referansını okuyun](https://pkg.go.dev/runtime#hdr-Environment_Variables).

## `file_server`

Varsayılan olarak, `php_server` yönergesi, kök dizinde depolanan statik dosyaları (varlıkları) sunmak için otomatik olarak bir dosya sunucusu kurar.

Bu özellik kullanışlıdır, ancak bir maliyeti vardır.
Bunu devre dışı bırakmak için aşağıdaki yapılandırmayı kullanın:

```caddyfile
php_server {
    file_server off
}
```

## `try_files`

Statik dosyalar ve PHP dosyaları dışında, `php_server` uygulamanızın index ve dizin index dosyalarını da sunmaya çalışacaktır (`/path/` -> `/path/index.php`). Dizin indexlerine ihtiyacınız yoksa,
`try_files` değerini açıkça şu şekilde tanımlayarak bunları devre dışı bırakabilirsiniz:

```caddyfile
php_server {
    try_files {path} index.php
    root /root/to/your/app # kökü buraya açıkça eklemek daha iyi önbelleğe alma sağlar
}
```

Bu, gereksiz dosya işlemlerinin sayısını önemli ölçüde azaltabilir (işçi modundaki bir Symfony uygulaması için istek başına yaklaşık %6 daha az CPU süresi).
Önceki yapılandırmanın işçi eşdeğeri şöyle olacaktır:

```caddyfile
route {
    php_server { # dosya sunucusuna hiç ihtiyacınız yoksa "php_server" yerine "php" kullanın
        root /root/to/your/app
        worker /path/to/worker.php {
            match * # tüm istekleri doğrudan işçiye gönder
        }
    }
}
```

Sıfır gereksiz dosya sistemi işlemi içeren alternatif bir yaklaşım, bunun yerine `php` yönergesini kullanmak ve dosyaları PHP'den yola göre ayırmaktır. Bu yaklaşım, tüm uygulamanızın tek bir giriş dosyası tarafından sunulması durumunda iyi çalışır.
Statik dosyaları bir `/assets` klasörünün arkasında sunan bir örnek [yapılandırma](config.md#caddyfile-yapılandırması) şöyle görünebilir:

```caddyfile
# Caddyfile: dosya sistemi aramalarını atlamak için statik varlıkları ve PHP isteklerini ayırın
route {
    @assets {
        path /assets/*
    }

    # /assets arkasındaki her şey dosya sunucusu tarafından işlenir
    file_server @assets {
        root /root/to/your/app
    }

    # /assets içinde olmayan her şey index veya işçi PHP dosyanız tarafından işlenir
    rewrite index.php
    php {
        root /root/to/your/app # kökü buraya açıkça eklemek daha iyi önbelleğe alma sağlar
    }
}
```

## Sıcak yollarda Caddyfile yer tutucularından kaçının

`root` ve `env` yönergelerinde [yer tutucular](https://caddyserver.com/docs/conventions#placeholders) kullanabilirsiniz.
Ancak bu, bu değerlerin önbelleğe alınmasını engeller ve önemli bir performans maliyeti getirir.

Mümkünse, bu yönergelerde yer tutuculardan kaçının.

## `resolve_root_symlink`

Varsayılan olarak, belge kökü sembolik bir bağlantıysa, FrankenPHP tarafından otomatik olarak çözümlenir (PHP'nin düzgün çalışması için bu gereklidir).
Belge kökü bir sembolik bağlantı değilse, bu özelliği devre dışı bırakabilirsiniz.

```caddyfile
php_server {
    resolve_root_symlink false
}
```

Bu, `root` yönergesi [yer tutucular](https://caddyserver.com/docs/conventions#placeholders) içeriyorsa performansı artıracaktır.
Diğer durumlarda kazanç ihmal edilebilir olacaktır.

## FrankenPHP günlük kaydı performansı

Günlük kaydı kuşkusuz çok faydalıdır, ancak tanım gereği
giriş/çıkış (I/O) işlemleri ve bellek tahsisleri gerektirir, bu da performansı önemli ölçüde düşürür.
[Günlük seviyesini](https://caddyserver.com/docs/caddyfile/options#log) doğru ayarladığınızdan emin olun
ve yalnızca gerekli olanı günlüğe kaydedin.

## FrankenPHP için PHP performans ayarlaması

FrankenPHP resmi PHP yorumlayıcısını kullanır.
PHP ile ilgili tüm olağan performans optimizasyonları FrankenPHP için de geçerlidir.

Özellikle:

- [OPcache](https://www.php.net/manual/book.opcache.php) eklentisinin kurulu, etkin ve doğru yapılandırılmış olduğunu kontrol edin
- [Composer otomatik yükleyici optimizasyonlarını](https://getcomposer.org/doc/articles/autoloader-optimization.md) etkinleştirin
- `realpath` önbelleğinin uygulamanızın ihtiyaçları için yeterince büyük olduğundan emin olun
- [ön yükleme (preloading)](https://www.php.net/manual/opcache.preloading.php) kullanın

Daha fazla ayrıntı için [Symfony performans ayarlama belgelerini](https://symfony.com/doc/current/performance.html) okuyun
(ipuçlarının çoğu Symfony kullanmasanız bile faydalıdır).

### OPcache

Varsayılan OPcache sınırları küçük uygulamalara göre belirlenmiştir.
Üretimdeki framework tabanlı bir uygulama için bunları yükseltin:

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

`opcache.validate_timestamps` değeri `0` olduğunda PHP, betiklerin değişip değişmediğini hiçbir zaman denetlemez:
her dağıtımdan sonra FrankenPHP sürecini yeniden başlatın, çünkü yapılandırmayı yeniden yüklemek veya işçileri yeniden başlatmak önbellekteki betikleri korur.

### JIT

PHP, [JIT derleyicisi](https://www.php.net/manual/opcache.configuration.php#ini.opcache.jit) devre dışı olarak gelir.
İzleyen (tracing) JIT'i etkinleştirmek, özellikle işçi modunda çoğu uygulamayı hızlandırır:

```caddyfile
{
	frankenphp {
		php_ini {
			opcache.jit tracing
		}
	}
}
```

Linux üzerinde PHP 8.6 ile, istek başına CPU süresi olarak ölçülmüştür:

| Uygulama | Klasik mod | İşçi modu            |
| -------- | ---------- | -------------------- |
| Symfony  | -5%        | -10% ila -15%        |
| Laravel  | -6%        | -7% ila -13% (Octane) |

JIT, derlenmiş kodu varsayılan olarak 64 MB'lık bir arabellekte saklar (`opcache.jit_buffer_size`).
`opcache_get_status()['jit']['buffer_free']` değeri `0`'a düşerse JIT yeni kod derlemeyi durdurur: arabellek boyutunu artırın.

JIT ile çökmeler yaşarsanız `opcache.jit disable` ile devre dışı bırakın ve [hatayı bildirin](https://github.com/php/php-src/issues).

## Kanonik HTTP başlık adlarını kullanın

FrankenPHP, yanıt başlıklarını Go'nun kanonik biçiminde saklar:
ilk harf ve kısa çizgiden sonra gelen her harf büyük, diğerleri küçüktür (`Content-Type`, `X-Request-Id`).
`header()` ile veya Symfony'nin `$response->headers->set()` yöntemi gibi bir framework aracılığıyla ayarlanan bir başlık adı küçük harfliyse,
Go her yanıt için bunun kanonik bir kopyasını ayırır.

```php
header('x-request-id: '.$id); // her yanıtta "X-Request-Id" olarak kopyalanır
header('X-Request-Id: '.$id); // olduğu gibi kullanılır
```

Küçük harfli her ad, yanıt başına yaklaşık 15 ns ve küçük bir bellek ayırmaya mal olur.
Kazanç küçük ama bedelsizdir: başlık adları büyük/küçük harfe duyarlı değildir ve PHP-FPM ile kullanılan Apache ve NGINX her iki yazımı da aynı şekilde ele alır.

`ETag` ve `WWW-Authenticate` gibi kısaltma içeren adların alışılmış yazımını koruyun.

## Yavaş uç noktalar için FrankenPHP iş parçacığı havuzunu bölme

Uygulamaların, yüksek yük altında güvenilmez olma eğiliminde olan veya sürekli olarak 10+ saniyede yanıt veren bir API gibi yavaş harici hizmetlerle etkileşime girmesi yaygındır.
Bu gibi durumlarda, adanmış "yavaş" havuzlara sahip olmak için iş parçacığı havuzunu bölmek faydalı olabilir.
Bu, yavaş uç noktaların tüm sunucu kaynaklarını/iş parçacıklarını tüketmesini önler ve
bir bağlantı havuzuna benzer şekilde, yavaş uç noktaya giden isteklerin eşzamanlılığını sınırlar.

```caddyfile
# Caddyfile: yavaş uç noktalar için adanmış FrankenPHP iş parçacığı havuzu
example.com {
    php_server {
        root /app/public # uygulamanızın kök dizini
        worker index.php {
            match /slow-endpoint/* # /slow-endpoint/* yollu tüm istekler bu iş parçacığı havuzu tarafından işlenir
            num 1 # /slow-endpoint/* ile eşleşen istekler için minimum 1 iş parçacığı
            max_threads 20 # gerekirse /slow-endpoint/* ile eşleşen istekler için 20 iş parçacığına kadar izin ver
        }
        worker index.php {
            match * # diğer tüm istekler ayrı olarak işlenir
            num 1 # yavaş uç noktalar takılmaya başlasa bile diğer istekler için minimum 1 iş parçacığı
            max_threads 20 # gerekirse diğer istekler için 20 iş parçacığına kadar izin ver
        }
    }
}
```

Genel olarak, mesaj kuyrukları gibi ilgili mekanizmaları kullanarak çok yavaş uç noktaları eşzamansız olarak ele almak da tavsiye edilir.
