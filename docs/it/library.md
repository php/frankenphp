---
title: Usare FrankenPHP come libreria Go
description: Incorporare PHP in qualsiasi programma Go con la libreria FrankenPHP, servire script PHP tramite net/http e associare i worker a istanze di server.
---

# Usare FrankenPHP come libreria Go

FrankenPHP non è solo un modulo Caddy: può essere incorporato come libreria in qualsiasi programma Go per eseguire script PHP con `net/http`.

I requisiti di compilazione sono gli stessi della [compilazione di FrankenPHP dai sorgenti](compile.md): un PHP compilato con la SAPI embed e ZTS abilitati, e i flag CGO corrispondenti.

## Per iniziare

Creare un `Server`, registrarlo durante l'inizializzazione di FrankenPHP e utilizzarlo come `http.Handler`.

Per un esempio minimo, vedere [https://pkg.go.dev](https://pkg.go.dev/github.com/dunglas/frankenphp#example-ServeHTTP)

`NewServer()` accetta la document root, seguita da opzioni:

- `WithServerName()`: nome leggibile utilizzato per attribuire worker, metriche e log al server (predefinito: `server_<idx>` al momento della registrazione)
- `WithServerSplitPath()`: suffissi per la divisione del percorso (predefinito: `[".php"]`)
- `WithServerEnv()`: variabili d'ambiente rese disponibili a ogni richiesta
- `WithServerLogger()`: `*slog.Logger` da utilizzare (predefinito: il logger globale)

`Init()` avvia il runtime PHP e deve essere chiamata esattamente una volta prima di servire richieste; `Shutdown()` lo arresta. `Validate()` accetta le stesse opzioni e indica se `Init()` le accetterebbe, senza avviare nulla: un host che sostituisce una configurazione in esecuzione dovrebbe chiamarla prima di arrestare quella attuale, poiché `Init()` segnala un errore di dichiarazione solo quando il runtime precedente non c'è più. Chiamare `Server.ServeHTTP()` prima di `Init()` o dopo `Shutdown()` restituisce `ErrNotRunning`. Lo stesso `*Server` può essere passato di nuovo a `Init()` dopo uno `Shutdown()`, ad esempio per ricaricare la configurazione.

## Più server

È possibile registrare più server contemporaneamente, ciascuno con la propria document root, il proprio ambiente e il proprio logger. Questo rispecchia ciò che fanno più blocchi `php_server` in un Caddyfile:

```go
// Registrazione di due server con document root separate
api, _ := frankenphp.NewServer("api/public/")
admin, _ := frankenphp.NewServer("admin/public/")

err := frankenphp.Init(
	frankenphp.WithServer(api),
	frankenphp.WithServer(admin),
)
```

Le richieste servite tramite `api.ServeHTTP()` vedono solo la configurazione (e, come descritto di seguito, i worker) di quel server.

## Worker

Gli [script worker](worker.md) si dichiarano con `WithWorkers()`. Un worker può essere associato a un server con `WithWorkerServerScope()`: solo le richieste gestite da questa istanza del server raggiungeranno il worker. Le richieste vengono associate in base al percorso dello script, o tramite un matcher personalizzato registrato con `WithWorkerMatcher()`:

```go
// Associazione dei worker a un server
server, _ := frankenphp.NewServer("public/")

err := frankenphp.Init(
	frankenphp.WithServer(server),
	frankenphp.WithWorkers("app", "public/index.php", 4,
		frankenphp.WithWorkerServerScope(server),
	),
	frankenphp.WithWorkers("api", "public/api.php", 2,
		frankenphp.WithWorkerServerScope(server),
		frankenphp.WithWorkerMatcher(func(r *http.Request) bool {
			return strings.HasPrefix(r.URL.Path, "/api/")
		}),
	),
)
```

I worker dichiarati senza un server associato sono globali: vengono associati in base al percorso del file su qualsiasi server. Poiché un worker globale non ha un insieme di richieste con cui effettuare la corrispondenza, combinare `WithWorkerMatcher()` con un worker globale è un errore di configurazione e `Init()` lo rifiuta.

## Opzioni per singola richiesta

`Server.ServeHTTP()` accetta delle `RequestOption` per sovrascrivere la configurazione del server per una singola richiesta, ad es. `WithRequestDocumentRoot()`, `WithRequestSplitPath()`, `WithRequestEnv()` o `WithRequestLogger()`.

## Compatibilità con l'API precedente a Server

La funzione a livello di pacchetto `frankenphp.ServeHTTP()` continua a funzionare senza registrare alcun server: le richieste preparate con `frankenphp.NewRequestWithContext()` vengono eseguite su un server di fallback interno che contiene la configurazione globale. Il nuovo codice dovrebbe preferire istanze esplicite di `Server`.
