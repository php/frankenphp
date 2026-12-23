---
title: "Funcionamento interno do FrankenPHP: threads, máquina de estados e CGO"
description: "Como o FrankenPHP funciona por dentro: pool de threads PHP ZTS, máquina de estados em Go, limite CGO com a SAPI do PHP, escalonamento automático e sandboxing de ambiente por thread."
---

# Funcionamento interno

Este documento explica a arquitetura interna do FrankenPHP, com foco no gerenciamento de threads, na máquina de estados e no limite CGO entre Go e C/PHP.

## Visão geral da arquitetura do FrankenPHP

O FrankenPHP incorpora o interpretador PHP diretamente no Go via CGO. Cada execução do PHP roda em uma thread POSIX real (não em uma goroutine), porque o modelo ZTS (Zend Thread Safety) do PHP exige isso. O Go orquestra essas threads por meio de uma máquina de estados, enquanto o C cuida do ciclo de vida da SAPI do PHP.

As principais camadas são:

1. **Camada Go** (arquivos `*.go` do nível superior, como `frankenphp.go`, `phpthread.go`, `thread*.go`, `scaling.go`): gerenciamento do pool de threads, roteamento de requisições, escalonamento automático
2. **Camada C** (`frankenphp.c`, `frankenphp.h`): implementação da SAPI do PHP, loop de execução de scripts, gerenciamento de superglobais
3. **Máquina de estados** (`internal/state/`): sincronização entre goroutines Go e threads C

## Tipos de threads do FrankenPHP

### Thread principal (`phpmainthread.go`)

A thread PHP principal (`phpMainThread`) inicializa o runtime do PHP:

1. Aplica as substituições do `php.ini`
2. Tira um snapshot do ambiente (`main_thread_env`) para o sandboxing
3. Inicia o módulo SAPI do PHP
4. Sinaliza ao lado Go que está pronta

Ela permanece ativa durante toda a vida do servidor. Todas as outras threads são iniciadas depois que ela sinaliza `Ready`.

### Threads regulares (`threadregular.go`)

Tratam scripts PHP clássicos, com uma requisição por invocação. Para cada requisição:

1. A thread recebe uma requisição via `requestChan` ou pelo `regularRequestChan` compartilhado
2. Retorna o nome do arquivo do script a partir de `beforeScriptExecution()`
3. A camada C executa o script PHP
4. `afterScriptExecution()` fecha o contexto da requisição

### Threads de worker (`threadworker.go`)

Mantêm um script PHP ativo ao longo de múltiplas requisições. O script PHP chama `frankenphp_handle_request()` em um loop:

1. `beforeScriptExecution()` retorna o nome do arquivo do script de worker
2. A camada C começa a executar o script PHP
3. O script PHP chama `frankenphp_handle_request()`, que chama `waitForWorkerRequest()` em Go
4. O Go bloqueia até que uma requisição chegue e, em seguida, configura o contexto da requisição
5. O callback PHP trata a requisição
6. `go_frankenphp_finish_worker_request()` limpa o contexto da requisição
7. O script PHP volta ao passo 3

Depois que o script termina, o worker é reiniciado imediatamente se tiver chegado a `frankenphp_handle_request()` pelo menos uma vez (quer a saída tenha sido limpa, quer tenha resultado de um erro fatal). O backoff exponencial só é aplicado a falhas consecutivas de inicialização, em que o script termina antes de chegar a `frankenphp_handle_request()`.

## Máquina de estados das threads do FrankenPHP

Cada thread tem um `ThreadState` (definido em `internal/state/state.go`) que rege seu ciclo de vida. A máquina de estados usa um `sync.RWMutex` para todas as transições de estado e um padrão de assinantes baseado em canais para as esperas bloqueantes.

### Estados das threads do FrankenPHP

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

O conjunto completo de estados é definido em `internal/state/state.go`:

| Estado                 | Descrição                                                                                             |
| ---------------------- | ----------------------------------------------------------------------------------------------------- |
| `Reserved`             | Slot de thread alocado, mas não inicializado. Pode ser inicializado sob demanda.                      |
| `BootRequested`        | A inicialização foi enfileirada (por exemplo, pela thread principal), mas a thread POSIX não iniciou. |
| `Booting`              | A thread POSIX subjacente está iniciando.                                                             |
| `Inactive`             | A thread está ativa, mas não tem nenhum handler atribuído. Consumo mínimo de memória.                 |
| `Ready`                | A thread tem um handler e está pronta para aceitar trabalho.                                          |
| `ShuttingDown`         | A thread está sendo encerrada.                                                                        |
| `Done`                 | A thread foi completamente encerrada. Volta para `Reserved` para possível reutilização.               |
| `Restarting`           | A thread de worker está sendo reiniciada (por exemplo, via API de administração ou monitor de arquivos). |
| `Yielding`             | A thread de worker cedeu o controle e está aguardando para ser reativada.                             |
| `Rebooting`            | A thread de worker está saindo do loop C para um reinício ZTS completo (por exemplo, `max_requests`). |
| `RebootReady`          | A thread C terminou e o estado ZTS foi limpo, pronta para criar uma nova thread C.                    |
| `TransitionRequested`  | Uma troca de handler foi solicitada pelo lado Go.                                                     |
| `TransitionInProgress` | A thread C confirmou a solicitação de transição.                                                      |
| `TransitionComplete`   | O lado Go instalou o novo handler.                                                                    |

### Principais operações da máquina de estados

**`RequestSafeStateChange(nextState)`**: A principal forma de goroutines externas solicitarem mudanças de estado. Ela:

- Tem sucesso atomicamente a partir de `Ready` ou `Inactive` (sob mutex)
- Retorna `false` imediatamente a partir de `ShuttingDown`, `Done` ou `Reserved`
- Bloqueia e tenta novamente a partir de qualquer outro estado, aguardando `Ready`, `Inactive` ou `ShuttingDown`

Isso garante exclusão mútua: apenas um entre `shutdown()`, `setHandler()` ou `drainWorkerThreads()` pode ter sucesso por vez em uma determinada thread.

**`WaitFor(states...)`**: Bloqueia até que a thread atinja um dos estados especificados. Usa um padrão de assinantes baseado em canais para que quem aguarda seja notificado de forma eficiente.

**`Set(nextState)`**: Mudança de estado incondicional. Usada pela própria thread (a partir de callbacks C) para sinalizar transições de estado.

**`CompareAndSwap(compareTo, swapTo)`**: Compare-and-swap atômico. Usado na inicialização.

### Protocolo de transição de handler

Quando uma thread precisa trocar de handler (por exemplo, de inativa para worker):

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

Esse protocolo garante que o ponteiro do handler nunca seja lido e escrito de forma concorrente.

### Protocolo de reinício de workers

Quando os workers são reiniciados (por exemplo, via API de administração):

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

## Limite CGO entre Go e PHP

### Funções Go exportadas

O código C chama funções Go por meio de exportações CGO. Os principais callbacks são:

| Função                                      | Chamada quando                                          |
| ------------------------------------------- | ------------------------------------------------------- |
| `go_frankenphp_before_script_execution`     | O loop C precisa do próximo script a ser executado      |
| `go_frankenphp_after_script_execution`      | O script PHP terminou de ser executado                  |
| `go_frankenphp_worker_handle_request_start` | `frankenphp_handle_request()` do worker é chamada       |
| `go_frankenphp_finish_worker_request`       | O manipulador de requisições do worker retornou         |
| `go_ub_write`                               | O PHP produz saída (`echo`, etc.)                       |
| `go_read_post`                              | O PHP lê o corpo do POST (`php://input`)                |
| `go_read_cookies`                           | O PHP lê os cookies                                     |
| `go_write_headers`                          | O PHP envia os cabeçalhos de resposta                   |
| `go_sapi_flush`                             | O PHP descarrega (flush) a saída                        |
| `go_log_attrs`                              | O PHP registra uma mensagem estruturada nos logs        |

Todas essas funções recebem um parâmetro `threadIndex` que identifica a thread chamadora. Trata-se de uma variável local à thread em C (`__thread uintptr_t thread_index`), definida durante a inicialização da thread.

### Loop principal da thread C

Cada thread PHP executa `php_thread()` em `frankenphp.c`:

```c
// frankenphp.c: loop principal de execução de scripts de php_thread()
while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
    php_request_startup();
    php_execute_script(&file_handle);
    php_request_shutdown();
    go_frankenphp_after_script_execution(thread_index, exit_status);
}
```

Os bailouts (erros fatais do PHP) são capturados por `zend_catch`, que marca a thread como não saudável e força a limpeza.

### Gerenciamento de memória através do limite CGO

- **Strings Go → C**: `C.CString()` aloca com `malloc()`. O lado C é responsável por liberar a memória (por exemplo, `frankenphp_free_request_context()` libera os dados dos cookies).
- **Fixação de strings Go**: `phpThread` (em `phpthread.go`) incorpora o [`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner) do Go. `thread.Pin()` / `thread.Unpin()` mantêm viva a memória Go referenciada pelo C sem copiá-la. A thread é desafixada após cada execução de script.
- **Memória do PHP**: gerenciada pelo gerenciador de memória do Zend (`emalloc`/`efree`). Liberada automaticamente no encerramento da requisição.

## Escalonamento automático das threads do FrankenPHP

O FrankenPHP pode escalar automaticamente o número de threads PHP com base na demanda (`scaling.go`).

### Configuração do escalonamento automático

- `num_threads`: Threads iniciadas na inicialização para as requisições que nenhum worker atende; as threads dos workers são adicionadas a esse número
- `max_threads`: Número máximo de threads permitidas, incluindo as dos workers e as escaladas automaticamente

### Aumento de escala

Uma goroutine dedicada lê de um `scaleChan` sem buffer:

1. Um manipulador de requisições não consegue encontrar uma thread disponível
2. Ele envia o contexto da requisição para `scaleChan`
3. A goroutine de escalonamento verifica:
   - A requisição está parada há tempo suficiente? (mínimo de 5ms)
   - O uso de CPU está abaixo do limite? (80%)
   - O limite de threads foi atingido?
4. Se todas as verificações passarem, uma nova thread é inicializada e atribuída

### Redução de escala

Uma goroutine separada verifica periodicamente (a cada 5s) se há threads escaladas automaticamente ociosas. Threads no estado `Ready` ociosas por mais tempo que `maxIdleTime` (padrão 5s) são convertidas para `Inactive` (até 10 por ciclo). Elas não são totalmente encerradas: existe um caminho de código para isso, mas ele está desabilitado no momento porque algumas extensões PECL vazam memória e impedem que as threads sejam encerradas corretamente.

## Sandboxing de ambiente por thread

O FrankenPHP isola as variáveis de ambiente em um sandbox por thread:

1. Na inicialização, a thread principal tira um snapshot de `os.Environ()` em `main_thread_env` (uma `HashTable` do PHP).
2. `$_SERVER` é construída a partir de uma cópia de `main_thread_env` mais as variáveis específicas da requisição (em `frankenphp_register_server_vars`). Ela é reconstruída para cada requisição, incluindo cada iteração de um script de worker.
3. `$_ENV` é preenchida a partir do mesmo snapshot por meio do hook `php_import_environment_variables` do PHP. No modo regular, isso acontece uma vez por execução de script; no modo worker, acontece uma vez quando o script de worker inicia e ela **não** é reconstruída entre as requisições do worker, e é por isso que as escritas em `$_ENV` vazam entre requisições (consulte [Modo Worker](worker.md)).
4. `frankenphp_getenv()` procura uma variável em camadas locais à thread, e a primeira correspondência vence: `sandboxed_env` (escritas e remoções de `putenv()`), `prepared_env` (o `env` da requisição atual, liberado após cada requisição do worker), `worker_env` (o `env` do script de worker, mantido para todas as suas requisições) e, por fim, `main_thread_env`. As escritas de `putenv()` vão apenas para `sandboxed_env` e **nunca** alteram o ambiente do sistema operacional global ao processo, portanto um valor definido por uma requisição não é visível para o lado Go/Caddy, para processos filhos (`proc_open`, `exec`, ...) nem para outras threads. Isso também evita condições de corrida no ambiente global do C.
5. `reset_sandboxed_environment()` libera `sandboxed_env` após cada execução de script PHP. No modo regular, isso ocorre a cada requisição; no modo worker, só é executada quando o próprio script de worker termina, portanto as escritas de `putenv()` são visíveis para as requisições de worker subsequentes na mesma thread até que o script seja reiniciado.

## Fluxo de requisições (modo regular)

1. A requisição HTTP chega ao Caddy
2. O módulo Caddy do FrankenPHP resolve o caminho do script PHP
3. Um `frankenPHPContext` é criado com as informações da requisição e do script
4. O contexto é enviado para uma thread regular disponível via `requestChan`
5. `beforeScriptExecution()` da thread retorna o nome do arquivo do script
6. A camada C executa o script PHP
7. Durante a execução, callbacks Go tratam da E/S (`go_ub_write`, `go_read_post`, etc.)
8. Após a execução, `afterScriptExecution()` sinaliza a conclusão
9. A resposta é enviada ao cliente

## Fluxo de requisições (modo worker)

1. A requisição HTTP chega ao Caddy
2. O módulo Caddy do FrankenPHP resolve o worker para essa requisição
3. Um `frankenPHPContext` é criado
4. O contexto é enviado para o `requestChan` do worker ou para o `requestChan` de uma thread específica
5. `waitForWorkerRequest()` da thread de worker o recebe
6. O callback de `frankenphp_handle_request()` do PHP é invocado
7. Depois que o callback retorna, `go_frankenphp_finish_worker_request()` faz a limpeza
8. O worker volta para `waitForWorkerRequest()`
