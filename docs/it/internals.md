---
title: "Funzionamento interno di FrankenPHP: thread, macchina a stati e CGO"
description: "Come funziona FrankenPHP internamente: pool di thread PHP ZTS, macchina a stati in Go, confine CGO con la SAPI PHP, ridimensionamento automatico e sandboxing dell'ambiente per thread."
---

# Funzionamento interno

Questo documento spiega l'architettura interna di FrankenPHP, concentrandosi sulla gestione dei thread, sulla macchina a stati e sul confine CGO tra Go e C/PHP.

## Panoramica dell'architettura di FrankenPHP

FrankenPHP incorpora l'interprete PHP direttamente in Go tramite CGO. Ogni esecuzione PHP avviene su un vero thread POSIX (non una goroutine), perché il modello ZTS (Zend Thread Safety) di PHP lo richiede. Go orchestra questi thread tramite una macchina a stati, mentre C gestisce il ciclo di vita della SAPI PHP.

I livelli principali sono:

1. **Livello Go** (file `*.go` di primo livello come `frankenphp.go`, `phpthread.go`, `thread*.go`, `scaling.go`): gestione del pool di thread, instradamento delle richieste, ridimensionamento automatico
2. **Livello C** (`frankenphp.c`, `frankenphp.h`): implementazione della SAPI PHP, ciclo di esecuzione degli script, gestione delle superglobali
3. **Macchina a stati** (`internal/state/`): sincronizzazione tra goroutine Go e thread C

## Tipi di thread di FrankenPHP

### Thread principale (`phpmainthread.go`)

Il thread PHP principale (`phpMainThread`) inizializza il runtime PHP:

1. Applica le sovrascritture di `php.ini`
2. Acquisisce un'istantanea dell'ambiente (`main_thread_env`) per il sandboxing
3. Avvia il modulo SAPI di PHP
4. Segnala al lato Go di essere pronto

Rimane attivo per l'intera vita del server. Tutti gli altri thread vengono avviati dopo che ha segnalato `Ready`.

### Thread regolari (`threadregular.go`)

Gestiscono gli script PHP classici, con una richiesta per invocazione. Per ogni richiesta:

1. Riceve una richiesta tramite `requestChan` o il canale condiviso `regularRequestChan`
2. Restituisce il nome del file dello script da `beforeScriptExecution()`
3. Il livello C esegue lo script PHP
4. `afterScriptExecution()` chiude il contesto della richiesta

### Thread worker (`threadworker.go`)

Mantengono attivo uno script PHP tra più richieste. Lo script PHP chiama `frankenphp_handle_request()` in un ciclo:

1. `beforeScriptExecution()` restituisce il nome del file dello script worker
2. Il livello C inizia a eseguire lo script PHP
3. Lo script PHP chiama `frankenphp_handle_request()`, che chiama `waitForWorkerRequest()` in Go
4. Go si blocca fino all'arrivo di una richiesta, quindi imposta il contesto della richiesta
5. Il callback PHP gestisce la richiesta
6. `go_frankenphp_finish_worker_request()` ripulisce il contesto della richiesta
7. Lo script PHP torna al passaggio 3

Dopo l'uscita dello script, il worker viene riavviato immediatamente se aveva raggiunto `frankenphp_handle_request()` almeno una volta (sia che l'uscita sia stata pulita, sia che derivi da un errore fatale). Il backoff esponenziale viene applicato solo agli errori di avvio consecutivi, in cui lo script esce prima di aver mai raggiunto `frankenphp_handle_request()`.

## Macchina a stati dei thread di FrankenPHP

Ogni thread ha un `ThreadState` (definito in `internal/state/state.go`) che ne governa il ciclo di vita. La macchina a stati utilizza un `sync.RWMutex` per tutte le transizioni di stato e un pattern di sottoscrizione basato su canali per le attese bloccanti.

### Stati dei thread di FrankenPHP

```text
Lifecycle:        Reserved → BootRequested → Booting → Inactive → Ready ⇄ (processing)
                                                                    ↓
Shutdown:                                                     ShuttingDown → Done → Reserved
                                                                    ↑
Restart (admin/watcher):                                      Restarting → Yielding → Ready
                                                                    ↑
ZTS reboot (max_requests):                                    Rebooting → RebootReady → Ready
                                                                    ↑
Handler transition:                                       TransitionRequested → TransitionInProgress → TransitionComplete
```

L'insieme completo degli stati è definito in `internal/state/state.go`:

| Stato                  | Descrizione                                                                                          |
| ---------------------- | ---------------------------------------------------------------------------------------------------- |
| `Reserved`             | Slot del thread allocato ma non avviato. Può essere avviato su richiesta.                            |
| `BootRequested`        | L'avvio è stato accodato (ad es. dal thread principale), ma il thread POSIX non è ancora partito.    |
| `Booting`              | Il thread POSIX sottostante è in fase di avvio.                                                      |
| `Inactive`             | Il thread è attivo ma non ha alcun gestore assegnato. Impronta di memoria minima.                    |
| `Ready`                | Il thread ha un gestore ed è pronto ad accettare lavoro.                                             |
| `ShuttingDown`         | Il thread è in fase di arresto.                                                                      |
| `Done`                 | Il thread si è arrestato completamente. Torna a `Reserved` per un eventuale riutilizzo.              |
| `Restarting`           | Il thread worker è in fase di riavvio (ad es. tramite l'API di amministrazione o il file watcher).   |
| `Yielding`             | Il thread worker ha ceduto il controllo ed è in attesa di essere riattivato.                         |
| `Rebooting`            | Il thread worker sta uscendo dal ciclo C per un riavvio ZTS completo (ad es. `max_requests`).        |
| `RebootReady`          | Il thread C è uscito e lo stato ZTS è stato ripulito, pronto a generare un nuovo thread C.           |
| `TransitionRequested`  | Il lato Go ha richiesto un cambio di gestore.                                                        |
| `TransitionInProgress` | Il thread C ha preso atto della richiesta di transizione.                                            |
| `TransitionComplete`   | Il lato Go ha installato il nuovo gestore.                                                           |

### Operazioni chiave della macchina a stati

**`RequestSafeStateChange(nextState)`**: il modo principale con cui le goroutine esterne richiedono cambi di stato. Questa operazione:

- Riesce in modo atomico da `Ready` o `Inactive` (sotto mutex)
- Restituisce immediatamente `false` da `ShuttingDown`, `Done` o `Reserved`
- Si blocca e riprova da qualsiasi altro stato, in attesa di `Ready`, `Inactive` o `ShuttingDown`

Questo garantisce la mutua esclusione: solo una tra `shutdown()`, `setHandler()` e `drainWorkerThreads()` può riuscire alla volta su un dato thread.

**`WaitFor(states...)`**: si blocca finché il thread non raggiunge uno degli stati specificati. Utilizza un pattern di sottoscrizione basato su canali, in modo che chi è in attesa venga notificato in modo efficiente.

**`Set(nextState)`**: cambio di stato incondizionato. Utilizzato dal thread stesso (dai callback C) per segnalare le transizioni di stato.

**`CompareAndSwap(compareTo, swapTo)`**: confronto e scambio atomico. Utilizzato per l'inizializzazione dell'avvio.

### Protocollo di transizione del gestore

Quando un thread deve cambiare il proprio gestore (ad es. da inattivo a worker):

```text
Go side (setHandler)           C side (PHP thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  TransitionRequested)
close(drainChan)
                               detects drain
                               Set(TransitionInProgress)
WaitFor(TransitionInProgress)
  → unblocked                  WaitFor(TransitionComplete)
handler = newHandler
drainChan = make(chan struct{})
Set(TransitionComplete)
                                 → unblocked
                               newHandler.beforeScriptExecution()
```

Questo protocollo garantisce che il puntatore al gestore non venga mai letto e scritto contemporaneamente.

### Protocollo di riavvio dei worker

Quando i worker vengono riavviati (ad es. tramite l'API di amministrazione):

```text
Go side (RestartWorkers)       C side (worker thread)
─────────────────              ─────────────────
RequestSafeStateChange(
  Restarting)
close(drainChan)
                               detects drain in waitForWorkerRequest()
                               returns false → PHP script exits
                               beforeScriptExecution():
                                 state is Restarting →
                                 Set(Yielding)
WaitFor(Yielding)
  → unblocked                    WaitFor(Ready, ShuttingDown)
drainChan = make(chan struct{})
Set(Ready)
                                 → unblocked
                               beforeScriptExecution() recurse:
                                 state is Ready → normal execution
```

## Confine CGO tra Go e PHP

### Funzioni Go esportate

Il codice C chiama le funzioni Go tramite le esportazioni CGO. I callback principali sono:

| Funzione                                    | Chiamata quando                                             |
| ------------------------------------------- | ----------------------------------------------------------- |
| `go_frankenphp_before_script_execution`     | Il ciclo C ha bisogno del prossimo script da eseguire       |
| `go_frankenphp_after_script_execution`      | Lo script PHP ha terminato l'esecuzione                     |
| `go_frankenphp_worker_handle_request_start` | Viene chiamata `frankenphp_handle_request()` del worker     |
| `go_frankenphp_finish_worker_request`       | Il gestore delle richieste del worker è terminato           |
| `go_ub_write`                               | PHP produce output (`echo`, ecc.)                           |
| `go_read_post`                              | PHP legge il corpo POST (`php://input`)                     |
| `go_read_cookies`                           | PHP legge i cookie                                          |
| `go_write_headers`                          | PHP invia gli header di risposta                            |
| `go_sapi_flush`                             | PHP svuota il buffer di output                              |
| `go_log_attrs`                              | PHP registra un messaggio di log strutturato                |

Tutte queste funzioni ricevono un parametro `threadIndex` che identifica il thread chiamante. Si tratta di una variabile locale al thread in C (`__thread uintptr_t thread_index`), impostata durante l'inizializzazione del thread.

### Ciclo principale del thread C

Ogni thread PHP esegue `php_thread()` in `frankenphp.c`:

```c
// frankenphp.c: php_thread() ciclo principale di esecuzione degli script
while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
    php_request_startup();
    php_execute_script(&file_handle);
    php_request_shutdown();
    go_frankenphp_after_script_execution(thread_index, exit_status);
}
```

I bailout (errori fatali di PHP) vengono intercettati da `zend_catch`, che contrassegna il thread come non integro e forza la pulizia.

### Gestione della memoria attraverso il confine CGO

- **Stringhe Go → C**: `C.CString()` alloca con `malloc()`. Il lato C è responsabile della liberazione (ad es. `frankenphp_free_request_context()` libera i dati dei cookie).
- **Pinning delle stringhe Go**: `phpThread` (in `phpthread.go`) incorpora il [`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner) di Go. `thread.Pin()` / `thread.Unpin()` mantengono attiva la memoria Go referenziata da C senza copiarla. Il pinning del thread viene rimosso dopo ogni esecuzione di script.
- **Memoria PHP**: gestita dal gestore di memoria di Zend (`emalloc`/`efree`). Liberata automaticamente alla chiusura della richiesta.

## Ridimensionamento automatico dei thread di FrankenPHP

FrankenPHP può ridimensionare automaticamente il numero di thread PHP in base alla domanda (`scaling.go`).

### Configurazione del ridimensionamento automatico

- `num_threads`: thread avviati all'inizio per le richieste non servite da alcun worker, a cui si aggiungono i thread worker
- `max_threads`: numero massimo di thread consentiti, inclusi i worker e i thread aggiunti dal ridimensionamento automatico

### Aumento dei thread

Una goroutine dedicata legge da un canale `scaleChan` senza buffer:

1. Un gestore di richieste non riesce a trovare un thread disponibile
2. Invia il contesto della richiesta a `scaleChan`
3. La goroutine di ridimensionamento verifica:
   - La richiesta è in stallo da abbastanza tempo? (minimo 5ms)
   - L'utilizzo della CPU è al di sotto della soglia? (80%)
   - Il limite di thread è stato raggiunto?
4. Se tutte le verifiche hanno esito positivo, un nuovo thread viene avviato e assegnato

### Riduzione dei thread

Una goroutine separata cerca periodicamente (ogni 5s) i thread inattivi aggiunti dal ridimensionamento automatico. I thread in stato `Ready` inattivi per più di `maxIdleTime` (predefinito 5s) vengono convertiti in `Inactive` (fino a 10 per ciclo). Non vengono arrestati completamente: esiste un percorso di codice per farlo, ma è attualmente disabilitato perché alcune estensioni PECL perdono memoria e impediscono ai thread di arrestarsi correttamente.

## Sandboxing dell'ambiente per thread

FrankenPHP isola le variabili d'ambiente in una sandbox per ogni thread:

1. All'avvio, il thread principale acquisisce un'istantanea di `os.Environ()` in `main_thread_env` (una `HashTable` PHP).
2. `$_SERVER` viene costruita da una copia di `main_thread_env` più le variabili specifiche della richiesta (in `frankenphp_register_server_vars`). Viene ricostruita per ogni richiesta, inclusa ogni iterazione di uno script worker.
3. `$_ENV` viene popolata dalla stessa istantanea tramite l'hook `php_import_environment_variables` di PHP. In modalità regolare ciò avviene una volta per ogni esecuzione di script; in modalità worker avviene una volta all'avvio dello script worker e **non** viene ricostruita tra le richieste del worker, motivo per cui le scritture su `$_ENV` si propagano tra le richieste (vedere [Modalità worker](worker.md)).
4. `frankenphp_getenv()` cerca una variabile in livelli locali al thread, e vince la prima corrispondenza: `sandboxed_env` (scritture e rimozioni di `putenv()`), `prepared_env` (l'`env` della richiesta corrente, rilasciato dopo ogni richiesta del worker), `worker_env` (l'`env` dello script worker, mantenuto per tutte le sue richieste), quindi `main_thread_env`. Le scritture di `putenv()` finiscono solo in `sandboxed_env` e non modificano **mai** l'ambiente del sistema operativo globale del processo, quindi un valore impostato da una richiesta non è visibile al lato Go/Caddy, ai processi figli (`proc_open`, `exec`, ...) o ad altri thread. Questo evita anche race condition sull'ambiente C globale.
5. `reset_sandboxed_environment()` rilascia `sandboxed_env` dopo ogni esecuzione di uno script PHP. In modalità regolare ciò avviene per ogni richiesta; in modalità worker viene eseguita solo quando lo script worker stesso esce, quindi le scritture di `putenv()` sono visibili alle richieste successive del worker sullo stesso thread fino al riavvio dello script.

## Flusso di una richiesta (modalità regolare)

1. La richiesta HTTP arriva a Caddy
2. Il modulo Caddy di FrankenPHP risolve il percorso dello script PHP
3. Viene creato un `frankenPHPContext` con le informazioni sulla richiesta e sullo script
4. Il contesto viene inviato a un thread regolare disponibile tramite `requestChan`
5. `beforeScriptExecution()` del thread restituisce il nome del file dello script
6. Il livello C esegue lo script PHP
7. Durante l'esecuzione, i callback Go gestiscono l'I/O (`go_ub_write`, `go_read_post`, ecc.)
8. Dopo l'esecuzione, `afterScriptExecution()` segnala il completamento
9. La risposta viene inviata al client

## Flusso di una richiesta (modalità worker)

1. La richiesta HTTP arriva a Caddy
2. Il modulo Caddy di FrankenPHP determina il worker per questa richiesta
3. Viene creato un `frankenPHPContext`
4. Il contesto viene inviato al `requestChan` del worker o al `requestChan` di un thread specifico
5. `waitForWorkerRequest()` del thread worker lo riceve
6. Viene invocato il callback di `frankenphp_handle_request()` di PHP
7. Al termine del callback, `go_frankenphp_finish_worker_request()` esegue la pulizia
8. Il worker torna a `waitForWorkerRequest()`
