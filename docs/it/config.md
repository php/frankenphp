---
title: Configurazione di FrankenPHP con Caddyfile, php.ini e variabili d'ambiente
description: Configura FrankenPHP e Caddy tramite Caddyfile, JSON o variabili d'ambiente, inclusa la configurazione del runtime PHP, la modalità worker, il monitoraggio dei file e le opzioni dei moduli.
---

# Configurazione

FrankenPHP, Caddy, così come i moduli [Mercure](mercure.md) e [Vulcain](https://vulcain.rocks), possono essere configurati utilizzando [i formati supportati da Caddy](https://caddyserver.com/docs/getting-started#your-first-config).

Il formato più comune è il `Caddyfile`, che è un formato di testo semplice e leggibile.
Per impostazione predefinita, FrankenPHP cercherà un `Caddyfile` nella directory corrente.
È possibile specificare un percorso personalizzato con l'opzione `-c` o `--config`.

Di seguito è mostrato un `Caddyfile` minimo per servire un'applicazione PHP:

```caddyfile
# Il nome host a cui rispondere
localhost

# Facoltativo, la directory da cui servire i file, altrimenti sarà usata la directory corrente
#root public/
php_server
```

Viene fornito un `Caddyfile` più avanzato che abilita più funzionalità e fornisce comode variabili di ambiente [nel repository FrankenPHP](https://github.com/php/frankenphp/blob/main/caddy/frankenphp/Caddyfile),
e con immagini Docker.

PHP stesso può essere configurato [utilizzando un file `php.ini`](https://www.php.net/manual/configuration.file.php).

A seconda del metodo di installazione, FrankenPHP e l'interprete PHP cercheranno i file di configurazione nelle posizioni descritte di seguito.

## Docker

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: il file di configurazione principale
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: file di configurazione aggiuntivi che vengono caricati automaticamente

PHP:

- `php.ini`: `/usr/local/etc/php/php.ini` (per impostazione predefinita non è fornito alcun `php.ini`)
- file di configurazione aggiuntivi: `/usr/local/etc/php/conf.d/*.ini`
- Estensioni PHP: `/usr/local/lib/php/extensions/no-debug-zts-<YYYYMMDD>/`
- Dovresti copiare un modello ufficiale fornito dal progetto PHP:

```dockerfile
FROM dunglas/frankenphp

# Produzione:
RUN cp $PHP_INI_DIR/php.ini-production $PHP_INI_DIR/php.ini

# O sviluppo:
RUN cp $PHP_INI_DIR/php.ini-development $PHP_INI_DIR/php.ini
```

## Pacchetti RPM e Debian

FrankenPHP:

- `/etc/frankenphp/Caddyfile`: il file di configurazione principale
- `/etc/frankenphp/Caddyfile.d/*.caddyfile`: file di configurazione aggiuntivi che vengono caricati automaticamente

PHP:

- `php.ini`: `/etc/php-zts/php.ini` (per impostazione predefinita viene fornito un file `php.ini` con preimpostazioni di produzione)
- file di configurazione aggiuntivi: `/etc/php-zts/conf.d/*.ini`

## Binario statico

FrankenPHP:

- Nella directory di lavoro corrente: `Caddyfile`

PHP:

- `php.ini`: La directory in cui viene eseguito `frankenphp run` o `frankenphp php-server`, quindi `/etc/frankenphp/php.ini`
- file di configurazione aggiuntivi: `/etc/frankenphp/php.d/*.ini`
- Estensioni PHP: non possono essere caricate, raggruppatele nel binario stesso
- copia uno tra `php.ini-production` o `php.ini-development` forniti [nei sorgenti PHP](https://github.com/php/php-src/).

## Configurazione Caddyfile

Le [direttive HTTP](https://caddyserver.com/docs/caddyfile/concepts#directives) `php_server` o `php` possono essere utilizzate all'interno dei blocchi del sito per servire la tua app PHP.

Esempio minimo:

```caddyfile
localhost {
	# Abilita la compressione (opzionale)
	encode zstd br gzip
	# Esegue i file PHP nella directory corrente e serve gli asset
	php_server
}
```

Puoi anche configurare esplicitamente FrankenPHP utilizzando l'[opzione globale](https://caddyserver.com/docs/caddyfile/concepts#global-options) `frankenphp`:

```caddyfile
{
	frankenphp {
		num_threads <num_threads> # Imposta il numero di thread PHP da avviare per le richieste non servite da un worker, i thread worker si aggiungono a questi. Predefinito: ciò che resta di 2x il numero di CPU disponibili una volta che i worker hanno i loro thread, almeno uno.
		max_threads <num_threads> # Limita il numero massimo di thread PHP che possono essere eseguiti contemporaneamente, inclusi i worker. Predefinito: i thread avviati all'avvio. Può essere impostato su 'auto'.
		max_wait_time <duration> # Imposta il tempo massimo di attesa di una richiesta per un thread PHP libero prima del timeout. Predefinito: disabilitato.
		max_idle_time <duration> # Imposta il tempo massimo di inattività di un thread autoscalato prima della disattivazione. Predefinito: 5s.
		max_requests <num> # (sperimentale) Imposta il numero massimo di richieste gestite da un thread PHP prima del riavvio, utile per mitigare memory leak. Si applica sia ai thread regolari che a quelli worker. Predefinito: 0 (illimitato).
		php_ini <key> <value> # Imposta una direttiva php.ini. Può essere usata più volte per impostare più direttive.
		worker {
			file <path> # Imposta il percorso dello script worker.
			num <num> # Imposta il numero di thread PHP da avviare, predefinito: 2x il numero di CPU disponibili.
			env <key> <value> # Imposta una variabile di ambiente aggiuntiva al valore specificato. Può essere specificata più volte per più variabili d'ambiente.
			watch <path> # Imposta il percorso da monitorare per le modifiche ai file. Può essere specificato più volte per più percorsi.
			name <name> # Imposta il nome del worker, usato nei log e nelle metriche. Predefinito: percorso assoluto del file worker
			max_consecutive_failures <num> # Imposta il numero massimo di errori consecutivi prima che il worker sia considerato non integro, -1 significa che il worker verrà sempre riavviato. Predefinito: 6.
		}
	}
}

# ...
```

In alternativa, è possibile utilizzare la forma breve di una riga dell'opzione `worker`:

```caddyfile
{
	frankenphp {
		worker <file> <num>
	}
}

# ...
```

Puoi anche definire più worker se servi più app sullo stesso server:

```caddyfile
app.example.com {
    root /path/to/app/public
	php_server {
		root /path/to/app/public # consente un migliore caching
		worker index.php <num>
	}
}

other.example.com {
    root /path/to/other/public
	php_server {
		root /path/to/other/public
		worker index.php <num>
	}
}

# ...
```

L'uso della direttiva `php_server` è generalmente ciò di cui hai bisogno,
ma se hai bisogno di un controllo completo, puoi utilizzare la direttiva `php` di livello inferiore.
La direttiva `php` passa tutti gli input a PHP, invece di verificare prima se
si tratta di un file PHP o meno. Maggiori informazioni sono disponibili nella [pagina delle prestazioni](performance.md#try_files).
Una richiesta il cui percorso non contiene alcuna delle estensioni di `split_path` riceve un 404, a meno che un worker non la gestisca.

L'utilizzo della direttiva `php_server` equivale a questa configurazione:

```caddyfile
route {
	# Aggiunge lo slash finale per le richieste di directory
	@canonicalPath {
		file {path}/index.php
		not path */
	}
	redir @canonicalPath ./{http.request.orig_uri.path.file_escaped}/{http.request.orig_uri.prefixed_query} 308
	# Se il file richiesto non esiste, prova i file index
	@indexFiles file {
		try_files {path} {path}/index.php index.php
		split_path .php
	}
	rewrite @indexFiles {http.matchers.file.relative}
	# FrankenPHP!
	@phpFiles path *.php
	php @phpFiles
	file_server
}
```

Le direttive `php_server` e `php` hanno le seguenti opzioni:

```caddyfile
php_server [<matcher>] {
	root <directory> # Imposta la cartella root del sito. Predefinito: direttiva `root`.
	split_path <delim...> # Imposta le sottostringhe per dividere l'URI in due parti. La prima sottostringa corrispondente che termina un segmento di percorso verrà utilizzata per separare le "path info" dal percorso. La prima parte viene suffissata con la sottostringa corrispondente e sarà considerata il nome effettivo della risorsa (script CGI). La seconda parte verrà impostata in PATH_INFO per l'utilizzo da parte dello script. Predefinito: `.php`
	resolve_root_symlink false # Disabilita la risoluzione della directory `root` al suo valore effettivo valutando un collegamento simbolico, se presente (abilitato per impostazione predefinita).
	name <name> # Imposta il nome per questo server, utilizzato per attribuire worker, metriche e log. Predefinito: il primo matcher host della route che lo contiene o il primo indirizzo del listener.
	env <key> <value> # Imposta una variabile di ambiente aggiuntiva al valore specificato. Può essere specificata più volte per più variabili d'ambiente.
	file_server off # Disabilita la direttiva file_server integrata.
	file_server { # Configura la direttiva file_server integrata. Accetta tutte le opzioni di file_server eccetto root, ad es. `precompressed zstd br gzip`.
		<options...>
	}
	request_body_timeout <duration> # Imposta un timeout di inattività sulle letture del corpo della richiesta: un client in stallo (POST lenta) viene interrotto con un 408 e lo script non viene eseguito sul corpo parziale, mentre un upload costante di qualsiasi dimensione ha successo. Predefinito: 60s. Impostare a 0 per disabilitare.
	worker { # Crea un worker specifico per questo server. Può essere specificato più volte per più worker.
		file <path> # Imposta il percorso dello script worker, può essere relativo alla root di php_server
		num <num> # Imposta il numero di thread PHP da avviare, predefinito: 2x il numero di CPU disponibili
		name <name> # Imposta il nome del worker, usato nei log e nelle metriche. Predefinito: percorso assoluto del file worker. Postfisso con un numero se il nome è già in uso.
		watch <path> # Imposta il percorso da monitorare per le modifiche ai file. Può essere specificato più volte per più percorsi.
		env <key> <value> # Imposta una variabile di ambiente aggiuntiva al valore specificato. Può essere specificata più volte per più variabili d'ambiente. Le variabili d'ambiente per questo worker vengono ereditate anche dal genitore php_server, ma possono essere sovrascritte qui.
		match <path> # associa il worker a un pattern di percorso. Sovrascrive try_files e può essere usato solo nella direttiva php_server.
	}
	worker <other_file> <num> # È anche possibile utilizzare la forma breve come nel blocco globale frankenphp.
}
```

### Monitoraggio delle modifiche ai file

Poiché i worker avviano l'applicazione una sola volta e la mantengono in memoria, eventuali modifiche
ai file PHP non si rifletteranno immediatamente.

I worker possono invece essere riavviati in caso di modifiche ai file tramite la direttiva `watch`.
Questo è utile per gli ambienti di sviluppo.

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch
		}
	}
}
```

Questa funzionalità viene spesso utilizzata in combinazione con il [ricaricamento a caldo](hot-reload.md).

Se la directory `watch` non è specificata, verrà impostata su `./**/*.{env,php,twig,yaml,yml}`,
che monitora tutti i file `.env`, `.php`, `.twig`, `.yaml` e `.yml` nella directory e nelle sottodirectory
in cui è stato avviato il processo FrankenPHP. In alternativa, è anche possibile specificare una o più directory tramite un
[pattern di nomi di file della shell](https://pkg.go.dev/path/filepath#Match):

```caddyfile
{
	frankenphp {
		worker {
			file  /path/to/app/public/worker.php
			watch /path/to/app # monitora tutti i file in tutte le sottodirectory di /path/to/app
			watch /path/to/app/*.php # monitora i file che terminano con .php in /path/to/app
			watch /path/to/app/**/*.php # monitora i file PHP in /path/to/app e nelle sottodirectory
			watch /path/to/app/**/*.{php,twig} # monitora i file PHP e Twig in /path/to/app e nelle sottodirectory
		}
	}
}
```

- Il pattern `**` indica il monitoraggio ricorsivo
- Le directory possono anche essere relative (rispetto a dove viene avviato il processo FrankenPHP)
- Se sono definiti più worker, tutti verranno riavviati quando un file cambia
- Fare attenzione al monitoraggio di file creati in fase di esecuzione (come i log) poiché potrebbero causare riavvii indesiderati dei worker.

Il file watcher si basa su [e-dant/watcher](https://github.com/e-dant/watcher).

## Associazione del worker a un percorso

Nelle applicazioni PHP tradizionali, gli script vengono sempre posizionati nella directory pubblica.
Questo vale anche per gli script worker, che sono trattati come qualsiasi altro script PHP.
Se invece si desidera posizionare lo script worker all'esterno della directory pubblica, è possibile farlo tramite la direttiva `match`.

La direttiva `match` è un'alternativa ottimizzata a `try_files` disponibile solo all'interno di `php_server` e `php`.
L'esempio seguente servirà sempre un file nella directory pubblica se presente,
altrimenti inoltrerà la richiesta al worker corrispondente al pattern di percorso.

```caddyfile
php_server {
	worker {
		file /path/to/worker.php # il file può trovarsi all'esterno del percorso pubblico
		match /api/* # tutte le richieste che iniziano con /api/ saranno gestite da questo worker
	}
}
```

Quando `match` instrada una richiesta a un worker, `PATH_INFO` e `DOCUMENT_URI` sono sempre vuoti. `SCRIPT_NAME` e `PHP_SELF` restituiscono il nome dello script worker quando si trova all'interno della root del documento, altrimenti sono vuoti.

## Riavvio dei thread dopo un certo numero di richieste (sperimentale)

FrankenPHP può riavviare automaticamente i thread PHP dopo che hanno gestito un determinato numero di richieste.
Quando un thread raggiunge il limite, viene completamente riavviato,
ripulendo tutta la memoria e lo stato. Gli altri thread continuano a servire le richieste durante il riavvio.

Se noti che la memoria cresce nel tempo, la correzione ideale è segnalare la perdita di memoria
al manutentore dell'estensione o della libreria responsabile.
Ma quando la correzione dipende da terze parti che non puoi controllare,
`max_requests` fornisce una soluzione pragmatica e auspicabilmente temporanea per la produzione:

```caddyfile
{
	frankenphp {
		max_requests 500
	}
}
```

## Variabili d'ambiente

Le seguenti variabili d'ambiente possono essere utilizzate per iniettare direttive Caddy nel `Caddyfile` senza modificarlo:

- `SERVER_NAME`: modifica [gli indirizzi su cui rimanere in ascolto](https://caddyserver.com/docs/caddyfile/concepts#addresses), i nomi host forniti saranno utilizzati anche per il certificato TLS generato
- `SERVER_ROOT`: modifica la directory root del sito, il valore predefinito è `public/`
- `CADDY_GLOBAL_OPTIONS`: inietta [opzioni globali](https://caddyserver.com/docs/caddyfile/options)
- `FRANKENPHP_CONFIG`: inietta la configurazione sotto la direttiva `frankenphp`

Come per le SAPI FPM e CLI, le variabili d'ambiente sono esposte per impostazione predefinita nella superglobale `$_SERVER`.

Il valore `S` della [direttiva PHP `variables_order`](https://www.php.net/manual/ini.core.php#ini.variables-order) è sempre equivalente a `ES` indipendentemente dalla posizione di `E` altrove in questa direttiva.

## Configurazione PHP

Per caricare [file di configurazione PHP aggiuntivi](https://www.php.net/manual/configuration.file.php#configuration.file.scan),
è possibile utilizzare la variabile d'ambiente `PHP_INI_SCAN_DIR`.
Quando impostata, PHP caricherà tutti i file con estensione `.ini` presenti nelle directory specificate.

È inoltre possibile modificare la configurazione PHP utilizzando la direttiva `php_ini` nel `Caddyfile`:

```caddyfile
{
    frankenphp {
        php_ini memory_limit 256M

        # oppure

        php_ini {
            memory_limit 256M
            max_execution_time 15
        }
    }
}
```

### Disabilitazione dell'HTTPS

Per impostazione predefinita, FrankenPHP abiliterà automaticamente l'HTTPS per tutti i nomi host, incluso `localhost`.
Se desideri disabilitare l'HTTPS (ad esempio in un ambiente di sviluppo), puoi impostare la variabile d'ambiente `SERVER_NAME` su `http://` o `:80`.

In alternativa, puoi utilizzare tutti gli altri metodi descritti nella [documentazione di Caddy](https://caddyserver.com/docs/automatic-https#activation).

Se desideri utilizzare l'HTTPS con l'indirizzo IP `127.0.0.1` anziché con il nome host `localhost`, leggi la sezione [problemi noti](known-issues.md#uso-di-https127001-con-docker).

### Full duplex (HTTP/1)

Quando si utilizza HTTP/1.x, potrebbe essere desiderabile abilitare la modalità full-duplex per consentire la scrittura di una risposta prima che l'intero corpo
sia stato letto (ad esempio: [Mercure](mercure.md), WebSocket, Server-Sent Events, ecc.).

Questa è una configurazione opzionale (opt-in) che deve essere aggiunta alle opzioni globali nel `Caddyfile`:

```caddyfile
{
  servers {
    enable_full_duplex
  }
}
```

> [!CAUTION]
>
> L'abilitazione di questa opzione potrebbe causare un deadlock nei vecchi client HTTP/1.x che non supportano il full-duplex.

Questa configurazione può essere impostata anche tramite la variabile d'ambiente `CADDY_GLOBAL_OPTIONS`:

```sh
CADDY_GLOBAL_OPTIONS="servers {
  enable_full_duplex
}"
```

Puoi trovare ulteriori informazioni su questa impostazione nella [documentazione di Caddy](https://caddyserver.com/docs/caddyfile/options#enable-full-duplex).

### Limite di dimensione del corpo della richiesta

Per limitare la dimensione dei corpi delle richieste, usa la direttiva [`request_body`](https://caddyserver.com/docs/caddyfile/directives/request_body):

```caddyfile
request_body {
	max_size 10MB
}
```

Le richieste con un corpo più grande ricevono una risposta `413 Request Entity Too Large`.
Se PHP legge il corpo prima che lo script inizi (richieste `POST` con un `Content-Type`, come i form e l'upload di file), lo script non viene eseguito.
Se lo script legge il corpo autonomamente, tramite `php://input` o `request_parse_body()`, la lettura genera un'eccezione `FrankenPHP\RequestBodyTooLargeException` una volta raggiunto il limite, in modo che un corpo troncato non venga mai scambiato per uno completo.

### Corpi delle richieste incompleti

Se il corpo non può essere letto interamente (il client chiude la connessione prima della fine del corpo, il corpo termina prima del `Content-Length` annunciato, un corpo chunked non viene terminato, uno stream HTTP/2 o HTTP/3 viene reimpostato oppure `request_body_timeout` scade), FrankenPHP rifiuta la richiesta con una risposta `400 Bad Request`, o `408 Request Timeout` in caso di timeout.
Se PHP legge il corpo prima che lo script inizi, lo script non viene eseguito.
Se lo script legge il corpo autonomamente, tramite `php://input` o `request_parse_body()`, la lettura genera un'eccezione `FrankenPHP\RequestBodyIncompleteException`, in modo che un corpo troncato non venga mai scambiato per uno completo. Se non è ancora stato inviato alcun header, la risposta 400 o 408 sostituisce l'output dello script.
`FrankenPHP\RequestBodyIncompleteException` e `FrankenPHP\RequestBodyTooLargeException` estendono entrambe `FrankenPHP\RequestBodyException`, quindi un solo `catch` le gestisce entrambe. Dopo una qualsiasi delle due, `php://input` viene letto come stringa vuota.

## Abilitazione della modalità di debug

Quando si utilizza l'immagine Docker, impostare la variabile d'ambiente `CADDY_GLOBAL_OPTIONS` su `debug` per abilitare la modalità di debug:

```console
docker run -v $PWD:/app/public \
    -e CADDY_GLOBAL_OPTIONS=debug \
    -p 80:80 -p 443:443 -p 443:443/udp \
    dunglas/frankenphp
```

## Completamento della shell

FrankenPHP fornisce il supporto integrato per il completamento della shell per Bash, Zsh, Fish e PowerShell. Questo abilita l'autocompletamento per tutti i comandi (inclusi i comandi personalizzati come `php-server`, `php-cli` e `extension-init`) e i relativi flag.

### Bash

Per caricare i completamenti nella sessione corrente della shell:

```console
source <(frankenphp completion bash)
```

Per caricare i completamenti per ogni nuova sessione, esegui:

**Linux:**

```console
frankenphp completion bash > /usr/share/bash-completion/completions/frankenphp
```

**macOS:**

```console
frankenphp completion bash > $(brew --prefix)/share/bash-completion/completions/frankenphp
```

### Zsh

Se il completamento della shell non è già abilitato nel tuo ambiente, dovrai abilitarlo. Puoi eseguire il comando seguente una volta sola:

```console
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

Per caricare i completamenti per ogni sessione, esegui una volta sola:

```console
frankenphp completion zsh > "${fpath[1]}/_frankenphp"
```

Dovrai avviare una nuova shell affinché questa configurazione abbia effetto.

### Fish

Per caricare i completamenti nella sessione corrente della shell:

```console
frankenphp completion fish | source
```

Per caricare i completamenti per ogni nuova sessione, esegui una volta sola:

```console
frankenphp completion fish > ~/.config/fish/completions/frankenphp.fish
```

### PowerShell

Per caricare i completamenti nella sessione corrente della shell:

```powershell
frankenphp completion powershell | Out-String | Invoke-Expression
```

Per caricare i completamenti per ogni nuova sessione, esegui una volta sola:

```powershell
frankenphp completion powershell | Out-File -FilePath (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")
Add-Content -Path $PROFILE -Value '. (Join-Path (Split-Path $PROFILE) "frankenphp.ps1")'
```

Dovrai avviare una nuova shell affinché questa configurazione abbia effetto.
