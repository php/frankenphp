# Katkıda bulunmak

FrankenPHP'nin mimarisine genel bir bakış (iş parçacığı türleri, durum makinesi, CGO sınırı, istek akışı) için [İç yapı belgesine](internals.md) bakın.

## PHP derleme

### Docker ile (Linux)

Geliştirme Docker imajını oluşturun:

```console
docker build -t frankenphp-dev -f dev.Dockerfile .
docker run --cap-add=SYS_PTRACE --security-opt seccomp=unconfined -p 8080:8080 -p 443:443 -p 443:443/udp -v $PWD:/go/src/app -it frankenphp-dev
```

İmaj genel geliştirme araçlarını (Go, GDB, Valgrind...) içerir ve aşağıdaki php ayar konumlarını kullanır

- php.ini: `/etc/frankenphp/php.ini` Varsayılan olarak geliştirme ön ayarlarına sahip bir php.ini dosyası sağlanır.
- ek yapılandırma dosyaları: `/etc/frankenphp/php.d/*.ini`
- php uzantıları: `/usr/lib/frankenphp/modules/`

Docker sürümünüz 23.0'dan düşükse, derleme dockerignore [pattern issue](https://github.com/moby/moby/pull/42676) nedeniyle başarısız olacaktır. Dizinleri `.dockerignore` dosyasına ekleyin:

```patch
 !testdata/*.php
 !testdata/*.txt
+!caddy
+!internal
```

### Docker olmadan (Linux ve macOS)

[Kaynaklardan derlemek için talimatları izleyin](https://frankenphp.dev/docs/compile/) ve `--debug` yapılandırma seçeneğini geçirin.

## Test senaryolarını çalıştırma

```console
export CGO_CFLAGS="-O0 -g $(php-config --includes)" CGO_LDFLAGS="$(php-config --ldflags) $(php-config --libs)"
go test -race -v ./...
```

## Caddy modülü

FrankenPHP Caddy modülü ile Caddy'yi oluşturun:

```console
cd caddy/frankenphp/
go build -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
cd ../../
```

Caddy'yi FrankenPHP Caddy modülü ile çalıştırın:

```console
cd testdata/
../caddy/frankenphp/frankenphp run
```

Sunucu `127.0.0.1:80` adresini dinliyor:

> [!NOTE]
> Docker kullanıyorsanız, konteynerin 80 numaralı bağlantı noktasını bağlamanız veya komutu konteynerin içinden çalıştırmanız gerekir

```console
curl -vk http://127.0.0.1/phpinfo.php
```

## Minimal test sunucusu

Minimal test sunucusunu oluşturun:

```console
cd internal/testserver/
go build
cd ../../
```

Test sunucusunu çalıştırın:

```console
cd testdata/
../internal/testserver/testserver
```

Sunucu `127.0.0.1:8080` adresini dinliyor:

```console
curl -v http://127.0.0.1:8080/phpinfo.php
```

## Windows'ta geliştirme

1. Git'i her zaman `lf` satır sonlarını kullanacak şekilde yapılandırın

   ```powershell
   git config --global core.autocrlf false
   git config --global core.eol lf
   ```

2. Visual Studio, Git ve Go'yu kurun:

   ```powershell
   winget install -e --id Microsoft.VisualStudio.2022.Community --override "--passive --wait --add Microsoft.VisualStudio.Workload.NativeDesktop --add Microsoft.VisualStudio.Component.VC.Llvm.Clang --includeRecommended"
   winget install -e --id GoLang.Go
   winget install -e --id Git.Git
   ```

3. vcpkg'yi kurun:

   ```powershell
   cd C:\
   git clone https://github.com/microsoft/vcpkg
   .\vcpkg\bootstrap-vcpkg.bat
   ```

4. [Windows için watcher kütüphanesinin en son sürümünü indirin](https://github.com/e-dant/watcher/releases) ve `C:\watcher` adlı bir dizine çıkarın
5. [Windows için PHP'nin ve PHP SDK'sının en son **Thread Safe** sürümünü indirin](https://windows.php.net/download/), bunları `C:\php` ve `C:\php-devel` adlı dizinlere çıkarın
6. FrankenPHP Git deposunu klonlayın:

   ```powershell
   git clone https://github.com/php/frankenphp C:\frankenphp
   cd C:\frankenphp
   ```

7. Bağımlılıkları yükleyin:

   ```powershell
   C:\vcpkg\vcpkg.exe install
   ```

8. Gerekli ortam değişkenlerini yapılandırın (PowerShell):

   ```powershell
   $env:PATH += ';C:\Program Files\Microsoft Visual Studio\2022\Community\VC\Tools\Llvm\bin'
   $env:CC = 'clang'
   $env:CXX = 'clang++'
   $env:CGO_CFLAGS = "-O0 -g -IC:\frankenphp\vcpkg_installed\x64-windows\include -IC:\watcher -IC:\php-devel\include -IC:\php-devel\include\main -IC:\php-devel\include\TSRM -IC:\php-devel\include\Zend -IC:\php-devel\include\ext"
   $env:CGO_LDFLAGS = '-LC:\frankenphp\vcpkg_installed\x64-windows\lib -lbrotlienc -LC:\watcher -llibwatcher-c -LC:\php -LC:\php-devel\lib -lphp8ts -lphp8embed'
   ```

9. Testleri çalıştırın:

   ```powershell
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' ./...
   cd caddy
   go test -race -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim ./...
   cd ..
   ```

10. Binary dosyasını derleyin:

    ```powershell
    cd caddy/frankenphp
    go build -ldflags '-extldflags="-fuse-ld=lld"' -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim
    cd ../..
    ```

## Docker imajlarını yerel olarak oluşturma

Bake (pişirme) planını yazdırın:

```console
docker buildx bake -f docker-bake.hcl --print
```

Yerel olarak amd64 için FrankenPHP imajları oluşturun:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/amd64"
```

Yerel olarak arm64 için FrankenPHP imajları oluşturun:

```console
docker buildx bake -f docker-bake.hcl --pull --load --set "*.platform=linux/arm64"
```

FrankenPHP imajlarını arm64 ve amd64 için sıfırdan oluşturun ve Docker Hub'a gönderin:

```console
docker buildx bake -f docker-bake.hcl --pull --no-cache --push
```

## Statik derlemelerle segmentasyon hatalarında hata ayıklama

1. FrankenPHP binary dosyasının hata ayıklama sürümünü GitHub'dan indirin veya hata ayıklama sembollerini içeren özel statik derlemenizi oluşturun:

   ```console
   docker buildx bake \
       --load \
       --set static-builder.args.DEBUG_SYMBOLS=1 \
       --set "static-builder.platform=linux/amd64" \
       static-builder
   docker cp $(docker create --name static-builder-musl dunglas/frankenphp:static-builder-musl):/go/src/app/dist/frankenphp-linux-$(uname -m) frankenphp
   ```

2. Mevcut `frankenphp` sürümünüzü hata ayıklama FrankenPHP çalıştırılabilir dosyasıyla değiştirin
3. FrankenPHP'yi her zamanki gibi başlatın (alternatif olarak FrankenPHP'yi doğrudan GDB ile başlatabilirsiniz: `gdb --args frankenphp run`)
4. GDB ile sürece bağlanın:

   ```console
   gdb -p `pidof frankenphp`
   ```

5. Gerekirse, GDB kabuğuna `continue` yazın
6. FrankenPHP'nin çökmesini sağlayın
7. GDB kabuğuna `bt` yazın
8. Çıktıyı kopyalayın

## GitHub Actions'ta segmentasyon hatalarında hata ayıklama

1. `.github/workflows/tests.yml` dosyasını açın
2. PHP hata ayıklama sembollerini etkinleştirin

   ```patch
       - uses: shivammathur/setup-php@v2
         # ...
         env:
           phpts: ts
   +       debug: true
   ```

3. Konteynere bağlanmak için `tmate`i etkinleştirin

   ```patch
       - name: Set CGO flags
         run: echo "CGO_CFLAGS=-O0 -g $(php-config --includes)" >> "$GITHUB_ENV"
   +   - run: |
   +       sudo apt install gdb
   +       mkdir -p /home/runner/.config/gdb/
   +       printf "set auto-load safe-path /\nhandle SIG34 nostop noprint pass" > /home/runner/.config/gdb/gdbinit
   +   - uses: mxschmitt/action-tmate@v3
   ```

4. Konteynere bağlanın
5. `frankenphp.go` dosyasını açın
6. `cgosymbolizer`'ı etkinleştirin

   ```patch
   -	//_ "github.com/ianlancetaylor/cgosymbolizer"
   +	_ "github.com/ianlancetaylor/cgosymbolizer"
   ```

7. Modülü indirin: `go get`
8. Konteynerde GDB ve benzerlerini kullanabilirsiniz:

   ```console
   go test -tags nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim -c -ldflags=-w
   gdb --args frankenphp.test -test.run ^MyTest$
   ```

9. Hata düzeltildiğinde, tüm bu değişiklikleri geri alın

## Geliştirme ortamı kurulumu (WSL/Unix)

### İlk kurulum

[Kaynak kodlardan derleme](https://frankenphp.dev/docs/compile/) talimatlarını izleyin.
Adımlar aşağıdaki ortamı varsayar:

- Go, `/usr/local/go` konumuna kurulu
- PHP kaynağı `~/php-src` dizinine klonlanmış
- PHP şu konumda derlenmiş: `/usr/local/bin/php`
- FrankenPHP kaynağı `~/frankenphp` dizinine klonlanmış

### CGO ara kodu/PHP kaynak geliştirmesi için CLion kurulumu

1. CLion'u kurun (ana işletim sisteminize)

   - [JetBrains](https://www.jetbrains.com/clion/download/) sitesinden indirin
   - Başlatın (Windows'taysanız WSL içinde):

     ```bash
     clion &>/dev/null
     ```

2. Projeyi CLion'da açın

   - CLion'u açın → Open → `~/frankenphp` dizinini seçin
   - Bir derleme zinciri ekleyin: Settings → Build, Execution, Deployment → Custom Build Targets
   - Herhangi bir Build Target seçin, `Build` altında bir External Tool ayarlayın (örneğin go build olarak adlandırın)
   - frankenphp'yi sizin için derleyen, `go_compile_frankenphp.sh` adlı bir sarmalayıcı betik oluşturun

   ```bash
   CGO_CFLAGS="-O0 -g" ./go.sh
   ```

   - Program altında `go_compile_frankenphp.sh` dosyasını seçin
   - Arguments alanını boş bırakın
   - Working Directory: `~/frankenphp/caddy/frankenphp`

3. Çalıştırma hedeflerini yapılandırın

   - Run → Edit Configurations bölümüne gidin
   - Şunu oluşturun:
     - frankenphp:
       - Type: Native Application
       - Target: oluşturduğunuz `go build` hedefini seçin
       - Executable: `~/frankenphp/caddy/frankenphp/frankenphp`
       - Arguments: frankenphp'yi başlatmak istediğiniz argümanlar, örn. `php-cli test.php`

4. Go dosyalarında CLion'dan hata ayıklayın

   - Soldaki Project görünümünde bir \*.go dosyasına sağ tıklayın
   - Override file type → C/C++

   Artık C, C++ ve Go dosyalarına kesme noktaları (breakpoint) yerleştirebilirsiniz.
   php-src'den yapılan içe aktarmalarda sözdizimi vurgulaması elde etmek için CLion'a include yollarını bildirmeniz gerekebilir.
   `~/frankenphp` içinde aşağıdaki içeriğe sahip bir `compile_flags.txt` dosyası oluşturun:

   ```gcc
   -I/usr/local/include/php
   -I/usr/local/include/php/Zend
   -I/usr/local/include/php/main
   -I/usr/local/include/php/TSRM
   ```

---

### FrankenPHP geliştirmesi için GoLand kurulumu

Birincil Go geliştirmesi için GoLand kullanın, ancak hata ayıklayıcısı C kodunda hata ayıklayamaz.

1. GoLand'i kurun (ana işletim sisteminize)

   - [JetBrains](https://www.jetbrains.com/go/download/) sitesinden indirin

     ```bash
     goland &>/dev/null
     ```

2. GoLand'de açın

   - GoLand'i başlatın → Open → `~/frankenphp` dizinini seçin

---

### Go yapılandırması

- Go Build seçin
  - Name `frankenphp`
  - Run kind: Directory
- Directory: `~/frankenphp/caddy/frankenphp`
- Output directory: `~/frankenphp/caddy/frankenphp`
- Working directory: `~/frankenphp/caddy/frankenphp`
- Environment (kendi $(php-config ...) çıktınıza göre ayarlayın):
  `CGO_CFLAGS=-O0 -g -I/usr/local/include/php -I/usr/local/include/php/main -I/usr/local/include/php/TSRM -I/usr/local/include/php/Zend -I/usr/local/include/php/ext -I/usr/local/include/php/ext/date/lib;CGO_LDFLAGS=-lm -lpthread -lsqlite3 -lxml2 -lbrotlienc -lbrotlidec -lbrotlicommon -lwatcher`
- Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
- Program arguments: örn. `php-cli -i`

C dosyalarında GoLand'den hata ayıklamak için

- Soldaki Project görünümünde bir \*.c dosyasına sağ tıklayın
- Override file type → Go

Artık C, C++ ve Go dosyalarına kesme noktaları yerleştirebilirsiniz.

---

### Windows'ta GoLand kurulumu

1. [Windows'ta geliştirme bölümünü](#windowsta-geliştirme) izleyin

2. GoLand'i kurun

   - [JetBrains](https://www.jetbrains.com/go/download/) sitesinden indirin
   - GoLand'i başlatın

3. GoLand'de açın

   - **Open** seçin → `frankenphp` deposunu klonladığınız dizini seçin

4. Go Build'i yapılandırın

   - **Run** → **Edit Configurations** bölümüne gidin
   - **+** simgesine tıklayın ve **Go Build** seçin
   - Name: `frankenphp`
   - Run kind: **Directory**
   - Directory: `.\caddy\frankenphp`
   - Output directory: `.\caddy\frankenphp`
   - Working directory: `.\caddy\frankenphp`
   - Go tool arguments: `-tags=nobadger,nomysql,nopgx,deprecated_topic,deprecated_claim`
   - Environment variables: [Windows'ta geliştirme bölümüne](#windowsta-geliştirme) bakın
   - Program arguments: örn. `php-server`

---

### Hata ayıklama ve entegrasyon notları

- PHP'nin iç yapısında ve `cgo` ara kodunda hata ayıklamak için CLion kullanın
- Birincil Go geliştirmesi ve hata ayıklaması için GoLand kullanın
- Gerekirse birleşik C/Go hata ayıklaması için FrankenPHP, CLion'a bir çalıştırma yapılandırması olarak eklenebilir, ancak Go dosyalarında sözdizimi vurgulaması çalışmaz

## Çeşitli geliştirme kaynakları

- [uWSGI içine PHP gömme](https://github.com/unbit/uwsgi/blob/master/plugins/php/php_plugin.c)
- [NGINX Unit'te PHP gömme](https://github.com/nginx/unit/blob/master/src/nxt_php_sapi.c)
- [Go (go-php) içinde PHP gömme](https://github.com/deuill/go-php)
- [Go'da PHP gömme (GoEmPHP)](https://github.com/mikespook/goemphp)
- [C++'da PHP gömme](https://gist.github.com/paresy/3cbd4c6a469511ac7479aa0e7c42fea7)
- [Sara Golemon tarafından PHP'yi Genişletme ve Yerleştirme](https://books.google.fr/books?id=zMbGvK17_tYC&pg=PA254&lpg=PA254#v=onepage&q&f=false)
- [TSRMLS_CC de neyin nesi?](http://blog.golemon.com/2006/06/what-heck-is-tsrmlscc-anyway.html)
- [SDL bağları](https://pkg.go.dev/github.com/veandco/go-sdl2@v0.4.21/sdl#Main)

## Docker ile ilgili kaynaklar

- [Pişirme (bake) dosya tanımı](https://docs.docker.com/build/customize/bake/file-definition/)
- [`docker buildx build`](https://docs.docker.com/engine/reference/commandline/buildx_build/)

## Faydalı komut

```console
apk add strace util-linux gdb
strace -e 'trace=!futex,epoll_ctl,epoll_pwait,tgkill,rt_sigreturn' -p 1
```

## Dokümantasyonu çevirme

Dokümantasyonu ve siteyi yeni bir dile çevirmek için
şu adımları izleyin:

1. Bu deponun `docs/` dizininde, dilin 2 karakterli ISO koduyla adlandırılmış yeni bir dizin oluşturun
2. `docs/` dizininin kökündeki tüm `.md` dosyalarını yeni dizine kopyalayın (çeviri kaynağı olarak her zaman İngilizce sürümü kullanın, çünkü her zaman günceldir)
3. `README.md` ve `CONTRIBUTING.md` dosyalarını kök dizinden yeni dizine kopyalayın
4. Dosyaların içeriğini çevirin, ancak dosya adlarını değiştirmeyin; ayrıca `> [!` ile başlayan dizeleri çevirmeyin (bu, GitHub için özel bir işaretlemedir)
5. Çevirilerle birlikte bir Pull Request oluşturun
6. [Site deposunda](https://github.com/dunglas/frankenphp-website/tree/main), `content/`, `data/` ve `i18n/` dizinlerindeki çeviri dosyalarını kopyalayıp çevirin
7. Oluşturulan YAML dosyasındaki değerleri çevirin
8. Site deposunda bir Pull Request açın
