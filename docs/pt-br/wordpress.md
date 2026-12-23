---
title: Executando WordPress com FrankenPHP (HTTPS, HTTP/3, recarregamento instantâneo)
description: Como executar o WordPress com FrankenPHP, incluindo uma instalação mínima, um Caddyfile para produção e a ativação do recarregamento instantâneo via Mercure.
---

# WordPress

Execute o [WordPress](https://wordpress.org/) com FrankenPHP para aproveitar uma stack moderna e de alto desempenho com HTTPS automático, HTTP/3 e compressão Zstandard.

## Instalando o WordPress com FrankenPHP

1. [Baixe o WordPress](https://wordpress.org/download/)
2. Extraia o arquivo ZIP e abra um terminal no diretório extraído
3. Execute:

   ```console
   frankenphp php-server
   ```

4. Acesse `http://localhost/wp-admin/` e siga as instruções de instalação
5. Aproveite!

Para uma configuração pronta para produção, prefira usar `frankenphp run` com um `Caddyfile` como este:

```caddyfile
example.com

php_server
encode zstd br gzip
log
```

## Recarregamento instantâneo para WordPress

Para usar o recurso de [recarregamento instantâneo](hot-reload.md) com o WordPress, habilite o [Mercure](mercure.md) e adicione a subdiretiva `hot_reload` à diretiva `php_server` no seu `Caddyfile`:

```caddyfile
localhost

mercure {
    anonymous
}

php_server {
    hot_reload
}
```

Em seguida, adicione o código necessário para carregar as bibliotecas JavaScript no arquivo `functions.php` do seu tema WordPress:

```php
// wp-content/themes/<your-theme>/functions.php
function hot_reload() {
    ?>
    <?php if (isset($_SERVER['FRANKENPHP_HOT_RELOAD'])): ?>
        <meta name="frankenphp-hot-reload:url" content="<?=$_SERVER['FRANKENPHP_HOT_RELOAD']?>">
        <script src="https://cdn.jsdelivr.net/npm/idiomorph/dist/idiomorph.min.js"></script>
        <script src="https://cdn.jsdelivr.net/npm/frankenphp-hot-reload/+esm" type="module"></script>
    <?php endif ?>
    <?php
}
add_action('wp_head', 'hot_reload');
```

Por fim, execute `frankenphp run` a partir do diretório raiz do WordPress.
