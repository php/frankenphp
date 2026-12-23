---
title: Eseguire WordPress con FrankenPHP (HTTPS, HTTP/3, ricarica a caldo)
description: Come eseguire WordPress con FrankenPHP, inclusi un'installazione minima, un Caddyfile di produzione e l'abilitazione della ricarica a caldo tramite Mercure.
---

# WordPress

Eseguire [WordPress](https://wordpress.org/) con FrankenPHP per usufruire di uno stack moderno e ad alte prestazioni con HTTPS automatico, HTTP/3 e compressione Zstandard.

## Installare WordPress con FrankenPHP

1. [Scaricare WordPress](https://wordpress.org/download/)
2. Estrarre l'archivio ZIP e aprire un terminale nella cartella estratta
3. Eseguire:

   ```console
   frankenphp php-server
   ```

4. Aprire `http://localhost/wp-admin/` e seguire le istruzioni di installazione
5. Buon divertimento!

Per una configurazione pronta per la produzione, è preferibile utilizzare `frankenphp run` con un `Caddyfile` come questo:

```caddyfile
example.com

php_server
encode zstd br gzip
log
```

## Ricarica a caldo per WordPress

Per usare la funzionalità di [ricarica a caldo](hot-reload.md) con WordPress, abilitare [Mercure](mercure.md) e aggiungere la sotto-direttiva `hot_reload` alla direttiva `php_server` nel `Caddyfile`:

```caddyfile
localhost

mercure {
    anonymous
}

php_server {
    hot_reload
}
```

Aggiungere quindi il codice necessario per caricare le librerie JavaScript nel file `functions.php` del tema WordPress:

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

Infine, eseguire `frankenphp run` dalla cartella principale di WordPress.
