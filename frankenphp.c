#include "frankenphp.h"
#include <SAPI.h>
#include <Zend/zend_alloc.h>
#include <Zend/zend_exceptions.h>
#include <Zend/zend_interfaces.h>
#include <Zend/zend_smart_str.h>
#include <errno.h>
#include <ext/date/php_date.h>
#include <ext/spl/spl_exceptions.h>
#include <ext/standard/basic_functions.h>
#include <ext/standard/head.h>
#include <ext/standard/info.h>
#include <ext/standard/php_fopen_wrappers.h>
#ifdef HAVE_PHP_SESSION
#include <ext/session/php_session.h>
#endif
#include <inttypes.h>
#include <php.h>
#ifdef PHP_WIN32
#include <config.w32.h>
#include <win32/sockets.h>
#else
#include <php_config.h>
#endif
#include <main/php_streams.h>
#include <php_ini.h>
#include <php_main.h>
#include <php_network.h>
#include <php_output.h>
#include <php_variables.h>
#include <php_version.h>
#include <pthread.h>
#include <sapi/embed/php_embed.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#ifndef PHP_WIN32
#include <dlfcn.h>
#include <fcntl.h>
#include <unistd.h>
#endif
#if defined(__linux__)
#include <sys/prctl.h>
#elif defined(__APPLE__)
#include <mach-o/dyld.h>
#include <mach-o/getsect.h>
#include <mach/mach.h>
#elif defined(__FreeBSD__)
#include <pthread_np.h>
#include <sys/procctl.h>
#elif defined(__OpenBSD__)
#include <pthread_np.h>
#endif
#if defined(__APPLE__) || defined(__OpenBSD__) || defined(__NetBSD__) ||       \
    defined(__DragonFly__)
#define FRANKENPHP_KQUEUE_PARENT_DEATH 1
#include <sys/event.h>
#include <sys/types.h>
#endif

/* do_php_cli() only ships in the prebuilt Windows pack's php8embed.lib as an
 * LTCG (/GL) object, which lld-link cannot consume; Windows keeps using the
 * emulated CLI (see execute_script_cli). */
#if PHP_VERSION_ID >= 80600 && !defined(PHP_WIN32)
#include <sapi/cli/cli.h>
#endif
#include "emulate_php_cli.h"

#include "_cgo_export.h"
#include "frankenphp_arginfo.h"
#include "zval.h"

#if defined(PHP_WIN32) && defined(ZTS)
/* php8embed.lib's objects are built with ZEND_ENABLE_STATIC_TSRMLS_CACHE and
 * reference this per-binary TLS cache pointer. The pack headers leave
 * ZEND_ENABLE_STATIC_TSRMLS_CACHE undefined for consumers, so
 * ZEND_TSRMLS_CACHE_DEFINE() would expand to nothing and leave the symbol
 * unresolved; define the cache the same way the PHP binary itself does. */
TSRMLS_MAIN_CACHE_DEFINE()
#endif

/**
 * The list of modules to reload on each request. If an external module
 * requires to be reloaded between requests, it is possible to hook on
 * `sapi_module.activate` and `sapi_module.deactivate`.
 *
 * @see https://github.com/DataDog/dd-trace-php/pull/3169 for an example
 */
static const char *MODULES_TO_RELOAD[] = {
    "filter",
#ifndef HAVE_PHP_SESSION
    /* When the session extension is not visible at build time (e.g. it is
     * loaded as a shared module), frankenphp_reset_session_state() is
     * compiled out. Reset the session module through the registry instead so
     * PS(id) is cleared between worker requests and a stale id cannot bleed
     * across concurrent clients. See GHSA-v3ph-cgqh-r8p5.
     *
     * Unlike frankenphp_reset_session_state(), the module RSHUTDOWN frees
     * save handlers registered from the worker bootstrap; that is an
     * acceptable trade-off for a build where the extension isn't linked. */
    "session",
#endif
    NULL};

frankenphp_version frankenphp_get_version() {
  return (frankenphp_version){
      PHP_MAJOR_VERSION, PHP_MINOR_VERSION, PHP_RELEASE_VERSION,
      PHP_EXTRA_VERSION, PHP_VERSION,       PHP_VERSION_ID,
  };
}

frankenphp_config frankenphp_get_config() {
  return (frankenphp_config){
#ifdef ZTS
      true,
#else
      false,
#endif
#ifdef ZEND_SIGNALS
      true,
#else
      false,
#endif
#ifdef ZEND_MAX_EXECUTION_TIMERS
      true,
#else
      false,
#endif
  };
}

bool should_filter_var = 0;
bool original_user_abort_setting = 0;
frankenphp_interned_strings_t frankenphp_strings = {0};
HashTable *main_thread_env = NULL;
static HashTable *main_thread_server_base = NULL;

#if defined(__ELF__) && defined(__GNUC__)
#define THREAD_LOCAL __thread __attribute__((tls_model("local-exec")))
#else
#define THREAD_LOCAL __thread
#endif

static THREAD_LOCAL uintptr_t thread_index;
static THREAD_LOCAL bool is_worker_thread = false;
static THREAD_LOCAL bool is_background_worker = false;
/* Stop socket pair of a background worker thread: [0] is the script's end,
 * exposed via BackgroundWorker::getStream(); [1] is transferred to the Go
 * side, which closes it to signal a drain. */
static THREAD_LOCAL php_socket_t worker_stop_socks[2] = {SOCK_ERR, SOCK_ERR};
/* set by BackgroundWorker::ready() in the current run, the ready point of a
 * background worker */
static THREAD_LOCAL bool worker_ready = false;
/* the object BackgroundWorker::current() handed out in the current run, NULL
 * once nothing holds it anymore: its free hook clears this */
static THREAD_LOCAL zend_object *worker_current = NULL;
/* putenv() overrides layered over the other env tables, an IS_NULL entry
 * unsets the variable */
static THREAD_LOCAL HashTable *sandboxed_env = NULL;
static THREAD_LOCAL HashTable *kept_request_bodies = NULL;
/* prepared_env holds entries from php(_server)'s `env KEY VAL`, exposed to
 * getenv() and merged into $_ENV when 'E' is in variables_order. Separate from
 * putenv() so those don't leak into $_ENV. Released after each worker request
 * so its entries don't leak into the next one. */
static THREAD_LOCAL HashTable *prepared_env = NULL;
/* prepared_env of the worker script boot, kept for all its requests */
static THREAD_LOCAL HashTable *worker_env = NULL;

/* Published via SG(server_context) so ext-parallel children, which inherit
 * the parent's SG(server_context), can route SAPI callbacks back to the
 * parent's thread_index instead of their zero-initialized TLS. */
typedef struct {
  uintptr_t thread_index;
} frankenphp_server_ctx;
static THREAD_LOCAL frankenphp_server_ctx frankenphp_local_server_ctx;

uintptr_t frankenphp_thread_index(void) {
  frankenphp_server_ctx *ctx = (frankenphp_server_ctx *)SG(server_context);
  /* Fall back to the OS thread's own TLS before
   * frankenphp_update_request_context(). */
  return ctx == NULL ? thread_index : ctx->thread_index;
}

#ifndef PHP_WIN32
static bool is_forked_child = false;
static pid_t fork_parent_pid = 0;

static void frankenphp_fork_prepare(void) { fork_parent_pid = getpid(); }

#if defined(ZTS) && !defined(ZEND_SIGNALS)
/* Only the PHP CLI thread has access to pcntl's thread-local signal queue. */
static THREAD_LOCAL bool cli_active;

#ifdef __APPLE__
/* pthread_kill takes a non-reentrant lock when targeting another thread. */
extern int __pthread_kill(mach_port_t, int);
#define cli_self() pthread_mach_thread_np(pthread_self())
#define cli_kill __pthread_kill
#define cli_resent(i) ((i)->si_pid == getpid())

static _Atomic(__typeof__(&sigaction)) libc_sigaction = sigaction;
static __typeof__(sigaction) cli_sigaction;
static __typeof__(&sigprocmask) volatile libc_sigprocmask = sigprocmask;

/* Keep dispatch thread-local but honor explicit process-wide masks. */
static int cli_sigprocmask(int how, const sigset_t *set, sigset_t *old) {
  const char *name = cli_active ? get_active_function_name() : NULL;
  if (!cli_active || (name && !strcmp(name, "pcntl_sigprocmask"))) {
    return libc_sigprocmask(how, set, old);
  }
  return pthread_sigmask(how, set, old);
}

/* Mach-O binds libphp and independently loaded pcntl bundles to libSystem. */
static void bind_cli_image(const struct mach_header *mh, intptr_t slide) {
  Dl_info info, php;
  if (!dladdr(php_module_startup, &php) ||
      (mh != php.dli_fbase &&
       (!dladdr(mh, &info) || !strstr(info.dli_fname, "pcntl")))) {
    return;
  }

  /* The GOT is read-only. Lazy imports live in writable data. */
  mach_port_t task = mach_task_self();
  int prot = VM_PROT_READ | VM_PROT_WRITE | VM_PROT_COPY;
  for (int lazy = 0; lazy <= 1; lazy++) {
    unsigned long size;
    void **slots = (void **)getsectiondata(
        (const void *)mh, lazy ? "__DATA" : "__DATA_CONST",
        lazy ? "__la_symbol_ptr" : "__got", &size);

    for (size_t i = 0; slots && i < size / sizeof(*slots); i++) {
      if (slots[i] != libc_sigaction && slots[i] != libc_sigprocmask) {
        continue;
      }

      vm_address_t addr = (vm_address_t)&slots[i];
      if (!lazy && vm_protect(task, addr, sizeof(*slots), false, prot)) {
        continue;
      }

      slots[i] = slots[i] == libc_sigprocmask ? (void *)cli_sigprocmask
                                              : (void *)cli_sigaction;
      if (!lazy) {
        vm_protect(task, addr, sizeof(*slots), false, VM_PROT_READ);
      }
    }
  }
}

static void bind_cli_pcntl(void) {
  _dyld_register_func_for_add_image(bind_cli_image);
}

#else
#define cli_self pthread_self
#define cli_kill pthread_kill
#define cli_resent(i) ((i)->si_code != SI_USER && (i)->si_pid == getpid())
#define cli_sigaction sigaction

#if __has_feature(memory_sanitizer)
/* Let MSan track the previous action and signal handler arguments. */
extern __typeof__(sigaction) __interceptor_sigaction;
static _Atomic(__typeof__(&sigaction)) libc_sigaction = __interceptor_sigaction;
#else
extern __typeof__(sigaction) __sigaction __attribute__((weak));
static _Atomic(__typeof__(&sigaction)) libc_sigaction = __sigaction;
#endif

#if defined(RTLD_DEEPBIND) && PHP_VERSION_ID < 80500
/* Before PHP 8.5, glibc's deep binding lets pcntl.so bypass our sigaction
 * wrapper. PHP changed the CLI default in php/php-src#18612. */
void *dlopen(const char *path, int flags) {
  __typeof__(&dlopen) next = dlsym(RTLD_NEXT, "dlopen");
  const char *suffix = path ? strrchr(path, '/') : NULL;
  if (suffix && !strcmp(suffix, "/pcntl.so")) {
    flags &= ~RTLD_DEEPBIND;
  }
  return next(path, flags);
}
#endif
#endif /* __APPLE__ */

typedef void (*cli_signal_handler)(int, siginfo_t *, void *);

static _Atomic(__typeof__(cli_self())) cli_thread;
static struct cli_signal {
  _Atomic(cli_signal_handler) handler;
  atomic_uint users;
  atomic_uint busy;
  siginfo_t info;
} cli_signals[NSIG];

static void frankenphp_mark_fork_child(void) {
  is_forked_child = true;
  cli_thread = cli_self();

  /* Only the calling thread survives fork(). */
  for (int i = 1; i < NSIG; i++) {
    cli_signals[i].users = 0;
    cli_signals[i].busy = 0;
    cli_signals[i].info.si_signo = 0;
  }
}

static void forward_cli_signal(int sig, siginfo_t *info, void *context) {
  int saved_errno = errno;
  struct cli_signal *s = &cli_signals[sig];

  atomic_fetch_add(&s->users, 1);
  cli_signal_handler handler = atomic_load(&s->handler);
  if (handler) {
    bool local = cli_self() == cli_thread;

    /* Preserve the original sender when forwarding. A synchronous wait can
     * consume the wakeup, so saved metadata must never block delivery. */
    if (!atomic_exchange(&s->busy, true)) {
      if (!local) {
        s->info = *info;
      } else if (s->info.si_signo && cli_resent(info)) {
        *info = s->info;
        s->info.si_signo = 0;
      }
      s->busy = false;
    }

    if (local) {
      handler(sig, info, context);
    } else {
      cli_kill(cli_thread, sig);
    }
  }

  atomic_fetch_sub(&s->users, 1);
  errno = saved_errno;
}

/* Install the forwarder directly, without exposing pcntl's raw handler. */
int cli_sigaction(int sig, const struct sigaction *act, struct sigaction *old) {
  __typeof__(&sigaction) next = libc_sigaction;
  if (!next) {
    /* Shared musl hides __sigaction. */
    next = dlsym(RTLD_NEXT, "sigaction");
    libc_sigaction = next;
  }

  if (!cli_active || !act || !(act->sa_flags & SA_SIGINFO) ||
      (sig != SIGTERM && sig != SIGINT && sig != SIGHUP && sig != SIGQUIT &&
       sig != SIGUSR1 && sig != SIGUSR2 && sig != SIGALRM)) {
    return next(sig, act, old);
  }

  /* pcntl also restores SIG_DFL during request shutdown, outside PHP code. */
  if (act->sa_handler != SIG_DFL) {
    const char *name = get_active_function_name();
    if (!name || strcmp(name, "pcntl_signal")) {
      return next(sig, act, old);
    }
  }

  struct cli_signal *s = &cli_signals[sig];
  if (act->sa_handler != SIG_IGN && act->sa_handler != SIG_DFL) {
    struct sigaction copy = *act;
    s->handler = act->sa_sigaction;
    copy.sa_flags |= SA_ONSTACK;
    copy.sa_sigaction = forward_cli_signal;
    return next(sig, &copy, old);
  }

  /* Drain senders before pcntl restores SIG_DFL and the CLI thread exits. */
  if (atomic_exchange(&s->handler, NULL)) {
    while (atomic_load(&s->users)) {
      sched_yield();
    }
    s->info.si_signo = 0;
  }

  return next(sig, act, old);
}

#else
static void frankenphp_mark_fork_child(void) { is_forked_child = true; }
#endif /* ZTS && !ZEND_SIGNALS */

#if defined(FRANKENPHP_KQUEUE_PARENT_DEATH)
/* Watcher thread for platforms without a kernel parent-death signal.
 * Blocks in kevent() until the parent exits, then force-kills this child. */
static void *frankenphp_parent_death_watcher(void *arg) {
  pid_t ppid = (pid_t)(intptr_t)arg;
  int kq = kqueue();
  if (kq < 0) {
    _exit(1);
  }
  struct kevent kev;
  EV_SET(&kev, ppid, EVFILT_PROC, EV_ADD | EV_ONESHOT, NOTE_EXIT, 0, NULL);
  if (kevent(kq, &kev, 1, NULL, 0, NULL) < 0) {
    _exit(1);
  }
  struct kevent event;
  while (kevent(kq, NULL, 0, &event, 1, NULL) < 0 && errno == EINTR)
    ;
  _exit(1);
}
#endif

static void frankenphp_fork_child(void) {
  // a fork of a fork (e.g. a daemonizer) must outlive its short-lived parent
  if (is_forked_child) {
    return;
  }
  frankenphp_mark_fork_child();
#if defined(__linux__)
  // if the parent process dies between fork() and this prctl()
  if (prctl(PR_SET_PDEATHSIG, SIGKILL, 0, 0, 0) != 0 ||
      getppid() != fork_parent_pid) {
    _exit(1);
  }
#elif defined(__FreeBSD__)
  /* FreeBSD analogue of PR_SET_PDEATHSIG - except with
   * parent process death, rather than parent thread death. */
  int sig = SIGKILL;
  if (procctl(P_PID, 0, PROC_PDEATHSIG_CTL, &sig) != 0 ||
      getppid() != fork_parent_pid) {
    _exit(1);
  }
#elif defined(FRANKENPHP_KQUEUE_PARENT_DEATH)
  /* No kernel parent-death signal available; spawn a watcher that
   * blocks on EVFILT_PROC/NOTE_EXIT. */
  if (getppid() != fork_parent_pid) {
    _exit(1);
  }
  pthread_t watcher;
  if (pthread_create(&watcher, NULL, frankenphp_parent_death_watcher,
                     (void *)(intptr_t)fork_parent_pid) != 0) {
    _exit(1);
  }
  pthread_detach(watcher);
#endif
}

static void frankenphp_register_atfork(void) {
  pthread_atfork(frankenphp_fork_prepare, NULL, frankenphp_fork_child);
}

static void frankenphp_register_cli_atfork(void) {
  pthread_atfork(NULL, NULL, frankenphp_mark_fork_child);
}

/* pcntl signals delivered to a Go M segfault on PCNTL_G (no TSRM there)
 * Block these in a constructor so Go's schedinit captures
 * the mask and every M inherits it; execute_script_cli unblocks on its own
 * pthread. Caddy's `signal.Notify` keeps working via `runtime.ensureSigM`.
 * Limited to async-notify signals: Go's minitSignalMask re-unblocks anything
 * flagged _SigKill/_SigThrow/_SigUnblock on every M anyway. */
static void frankenphp_fill_cli_signal_set(sigset_t *s) {
  sigemptyset(s);
#ifdef SIGUSR1
  sigaddset(s, SIGUSR1);
#endif
#ifdef SIGUSR2
  sigaddset(s, SIGUSR2);
#endif
#ifdef SIGALRM
  sigaddset(s, SIGALRM);
#endif
}

#if defined(__linux__)
/* As PID 1, Go's re-raise of a C-thread fault is dropped and loops forever
 * (golang/go#59569). Go forwards C faults to handlers installed before it
 * starts; restoring SIG_DFL lets the re-executed fault kill the process. */
static void frankenphp_pid1_fatal_signal_handler(int sig, siginfo_t *info,
                                                 void *context) {
  (void)info;
  (void)context;
  signal(sig, SIG_DFL);
}

static void frankenphp_install_pid1_fatal_signal_handlers(void) {
  if (getpid() != 1) {
    return;
  }

  static const int signals[] = {SIGSEGV, SIGBUS, SIGFPE};
  for (size_t i = 0; i < sizeof(signals) / sizeof(signals[0]); i++) {
    struct sigaction previous;
    if (sigaction(signals[i], NULL, &previous) != 0 ||
        previous.sa_handler != SIG_DFL) {
      continue;
    }

    struct sigaction action;
    memset(&action, 0, sizeof(action));
    action.sa_sigaction = frankenphp_pid1_fatal_signal_handler;
    sigemptyset(&action.sa_mask);
    action.sa_flags = SA_SIGINFO | SA_ONSTACK;
    sigaction(signals[i], &action, NULL);
  }
}
#endif

__attribute__((constructor)) static void frankenphp_libpreinit(void) {
#if defined(__linux__)
  frankenphp_install_pid1_fatal_signal_handlers();
#endif

  sigset_t set;
  frankenphp_fill_cli_signal_set(&set);
  /* Single-threaded at this point (constructors run before Go's runtime),
   * so sigprocmask is sufficient and portable. */
  sigprocmask(SIG_BLOCK, &set, NULL);
}
#endif

/* Best-effort force-kill for stuck PHP threads.
 *
 * Each thread captures &EG(vm_interrupt) / &EG(timed_out) at boot and
 * hands them to Go via go_frankenphp_store_force_kill_slot. To kill,
 * Go passes the slot back to frankenphp_force_kill_thread, which stores
 * true into both bools (the VM bails through zend_timeout() at the next
 * opcode boundary) and then wakes any in-flight syscall:
 *   - Linux/FreeBSD: pthread_kill(SIGRTMIN+3) -> EINTR.
 *   - Windows: CancelSynchronousIo + QueueUserAPC for alertable I/O +
 *     SleepEx. Non-alertable Sleep (including PHP's usleep) stays stuck.
 *   - macOS: atomic-bool only; busy loops bail, blocking syscalls don't.
 *
 * Reserved signal: SIGRTMIN+3. PHP's pcntl_signal(SIGRTMIN+3, ...)
 * clobbers it. glibc NPTL reserves SIGRTMIN..SIGRTMIN+2; embedders with
 * their own Go signal usage may need to patch this constant.
 *
 * The slot lives Go-side on phpThread; the C side has no global table.
 * The signal handler is installed once via pthread_once. */
#ifdef PHP_WIN32
static void CALLBACK frankenphp_noop_apc(ULONG_PTR param) { (void)param; }
#endif

#ifdef FRANKENPHP_HAS_KILL_SIGNAL
/* No-op: delivery itself is what unblocks the syscall via EINTR. */
static void frankenphp_kill_signal_handler(int sig) { (void)sig; }

static pthread_once_t kill_signal_handler_installed = PTHREAD_ONCE_INIT;
/* Set to true only after sigaction() succeeds. force_kill_thread skips
 * pthread_kill when this is false, so a sigaction failure (invalid
 * signal number, exhausted handler slots, etc.) can't deliver the
 * signal with its default action (process termination). */
static atomic_bool kill_signal_handler_active;
static void install_kill_signal_handler(void) {
  /* No SA_RESTART so syscalls return EINTR rather than being restarted.
   * SA_ONSTACK guards against an accidental process-level delivery to a
   * Go-managed thread, where Go requires the alternate signal stack. */
  struct sigaction sa;
  memset(&sa, 0, sizeof(sa));
  sa.sa_handler = frankenphp_kill_signal_handler;
  sigemptyset(&sa.sa_mask);
  sa.sa_flags = SA_ONSTACK;
  if (sigaction(FRANKENPHP_KILL_SIGNAL, &sa, NULL) == 0) {
    atomic_store(&kill_signal_handler_active, true);
  }
}
#endif

/* Must run on the PHP thread itself: EG() resolves to its own TSRM
 * context and pthread_self() captures the right tid. */
static void frankenphp_register_thread_for_kill(uintptr_t idx) {
  force_kill_slot slot;
  memset(&slot, 0, sizeof(slot));
  slot.vm_interrupt = &EG(vm_interrupt);
  slot.timed_out = &EG(timed_out);
#ifdef FRANKENPHP_HAS_KILL_SIGNAL
  slot.tid = pthread_self();
  pthread_once(&kill_signal_handler_installed, install_kill_signal_handler);
#elif defined(PHP_WIN32)
  if (!DuplicateHandle(GetCurrentProcess(), GetCurrentThread(),
                       GetCurrentProcess(), &slot.thread_handle, 0, FALSE,
                       DUPLICATE_SAME_ACCESS)) {
    /* On failure, force_kill falls back to atomic-bool only. */
    slot.thread_handle = NULL;
  }
#endif
  go_frankenphp_store_force_kill_slot(idx, slot);
}

void frankenphp_force_kill_thread(force_kill_slot slot) {
  if (slot.vm_interrupt == NULL) {
    /* Boot aborted before the slot was published. */
    return;
  }

  /* Atomic stores first: by the time the thread wakes (signal-driven or
   * natural) the VM sees them and bails through zend_timeout(). */
  frankenphp_atomic_bool_store(slot.timed_out, true);
  frankenphp_atomic_bool_store(slot.vm_interrupt, true);

#ifdef FRANKENPHP_HAS_KILL_SIGNAL
  /* ESRCH (thread already exited) / EINVAL are both benign here.
   * Skip if sigaction() failed at install time: delivering an unhandled
   * SIGRTMIN+3 would terminate the process. */
  if (atomic_load(&kill_signal_handler_active)) {
    pthread_kill(slot.tid, FRANKENPHP_KILL_SIGNAL);
  }
#elif defined(PHP_WIN32)
  if (slot.thread_handle != NULL) {
    CancelSynchronousIo(slot.thread_handle);
    QueueUserAPC((PAPCFUNC)frankenphp_noop_apc, slot.thread_handle, 0);
  }
#endif
}

/* CloseHandle on Windows; no-op on POSIX. */
void frankenphp_release_thread_for_kill(force_kill_slot slot) {
#ifdef PHP_WIN32
  if (slot.thread_handle != NULL) {
    CloseHandle(slot.thread_handle);
  }
#else
  (void)slot;
#endif
}

/* Milliseconds on a clock that never goes back, for the deadlines of the
 * waits. */
static int64_t frankenphp_now_ms(void) {
#ifdef PHP_WIN32
  return (int64_t)GetTickCount64();
#else
  struct timespec now;
  clock_gettime(CLOCK_MONOTONIC, &now);

  return (int64_t)now.tv_sec * 1000 + now.tv_nsec / 1000000;
#endif
}

/* A thread that waits does so in slices of this long, so that a force-kill no
 * signal carries to it is noticed at the next one. */
#define FRANKENPHP_WAIT_SLICE_MS 1000

/* Stop channel of background workers: a socket pair, whose Go end is closed
 * on drain so the script's end reaches EOF. A pair rather than a pipe
 * because on Windows php_select() only really waits on sockets: before 8.5
 * it reports any other handle as always ready. */
static void frankenphp_worker_close_sock(php_socket_t s) {
  if (s == SOCK_ERR) {
    return;
  }
  /* php_network.h maps closesocket to close outside Windows */
  closesocket(s);
}

/* keep the pair out of processes the script may spawn: a child holding the Go
 * end would keep the script's end from ever reaching EOF */
static void frankenphp_worker_sock_no_inherit(php_socket_t s) {
#ifdef PHP_WIN32
  SetHandleInformation((HANDLE)s, HANDLE_FLAG_INHERIT, 0);
#else
  fcntl(s, F_SETFD, FD_CLOEXEC);
#endif
}

static void frankenphp_worker_close_stop_socks(void) {
  for (int i = 0; i < 2; i++) {
    frankenphp_worker_close_sock(worker_stop_socks[i]);
    worker_stop_socks[i] = SOCK_ERR;
  }
}

/* Resets the background worker state of the calling thread. The streams of
 * BackgroundWorker::getStream() do not own the socket, and request shutdown
 * destroyed the handles they belong to. */
static void frankenphp_reset_background_worker(void) {
  is_background_worker = false;
  worker_ready = false;
  /* let go of with the request of the run, see PHP_RSHUTDOWN(frankenphp) */
  worker_current = NULL;
  frankenphp_worker_close_stop_socks();
}

#ifdef PHP_WIN32
/* Windows has no socketpair() and PHP's emulation is not one: it binds a
 * listener to INADDR_ANY, reachable off the machine, and hands back whichever
 * connection arrives first. The pair is formed by hand instead, the way
 * libevent and Tor do it: loopback alone, and a connection is kept only when
 * it comes from the socket we connected with. */
#define FRANKENPHP_SOCK_PAIR_TRIES 8

#ifndef WSA_FLAG_NO_HANDLE_INHERIT
#define WSA_FLAG_NO_HANDLE_INHERIT 0x80
#endif

/* Not inheritable from the start: a process another thread spawns before
 * SetHandleInformation() would keep a copy, and delay the EOF of the drain
 * until it exits. Overlapped, as socket() makes them. */
static SOCKET frankenphp_sock_win32(void) {
  return WSASocketW(AF_INET, SOCK_STREAM, IPPROTO_TCP, NULL, 0,
                    WSA_FLAG_OVERLAPPED | WSA_FLAG_NO_HANDLE_INHERIT);
}

static int frankenphp_sock_pair_win32(php_socket_t socks[2]) {
  SOCKET listener = INVALID_SOCKET, client = INVALID_SOCKET,
         accepted = INVALID_SOCKET;
  struct sockaddr_in addr, local, peer;
  int addr_len = sizeof(addr), local_len = sizeof(local), peer_len,
      exclusive = 1;

  socks[0] = SOCK_ERR;
  socks[1] = SOCK_ERR;

  listener = frankenphp_sock_win32();
  if (listener == INVALID_SOCKET) {
    return -1;
  }

  /* nobody else may take this port from under the listener */
  setsockopt(listener, SOL_SOCKET, SO_EXCLUSIVEADDRUSE,
             (const char *)&exclusive, sizeof(exclusive));

  memset(&addr, 0, sizeof(addr));
  addr.sin_family = AF_INET;
  addr.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
  addr.sin_port = 0;

  if (bind(listener, (struct sockaddr *)&addr, sizeof(addr)) != 0 ||
      getsockname(listener, (struct sockaddr *)&addr, &addr_len) != 0 ||
      listen(listener, 1) != 0) {
    goto error;
  }

  client = frankenphp_sock_win32();
  if (client == INVALID_SOCKET ||
      connect(client, (struct sockaddr *)&addr, sizeof(addr)) != 0 ||
      getsockname(client, (struct sockaddr *)&local, &local_len) != 0) {
    goto error;
  }

  for (int attempt = 0; attempt < FRANKENPHP_SOCK_PAIR_TRIES; attempt++) {
    memset(&peer, 0, sizeof(peer));
    peer_len = sizeof(peer);
    accepted = accept(listener, (struct sockaddr *)&peer, &peer_len);
    if (accepted == INVALID_SOCKET) {
      goto error;
    }
    if (peer.sin_port == local.sin_port &&
        peer.sin_addr.s_addr == local.sin_addr.s_addr) {
      closesocket(listener);
      socks[0] = accepted;
      socks[1] = client;

      return 0;
    }

    /* somebody else got in: drop them and wait for our own connection */
    closesocket(accepted);
    accepted = INVALID_SOCKET;
  }

error:
  if (listener != INVALID_SOCKET) {
    closesocket(listener);
  }
  if (client != INVALID_SOCKET) {
    closesocket(client);
  }
  if (accepted != INVALID_SOCKET) {
    closesocket(accepted);
  }

  return -1;
}
#endif

static int frankenphp_worker_open_stop_pair(void) {
#ifdef PHP_WIN32
  if (frankenphp_sock_pair_win32(worker_stop_socks) != 0) {
    return -1;
  }
#else
#ifdef SOCK_CLOEXEC
  int type = SOCK_STREAM | SOCK_CLOEXEC;
#else
  int type = SOCK_STREAM;
#endif
  if (socketpair(AF_UNIX, type, 0, worker_stop_socks) != 0) {
    worker_stop_socks[0] = SOCK_ERR;
    worker_stop_socks[1] = SOCK_ERR;

    return -1;
  }
#endif
  /* redundant where SOCK_CLOEXEC applied; a fork()ed child (pcntl) still
   * inherits both ends and delays the EOF until it exits */
  frankenphp_worker_sock_no_inherit(worker_stop_socks[0]);
  frankenphp_worker_sock_no_inherit(worker_stop_socks[1]);

  return 0;
}

/* Marks the calling thread as a background worker, opens its stop socket pair
 * and transfers the Go side's end to the caller, clearing the TLS slot so a
 * later recycle won't double-close it. Returns -1 if the pair could not be
 * created. max_execution_time stays armed until ready(), see there. */
intptr_t frankenphp_set_background_worker_and_get_stop_sock(void) {
  frankenphp_reset_background_worker();
  is_background_worker = true;

  if (frankenphp_worker_open_stop_pair() != 0) {
    return -1;
  }

  intptr_t s = (intptr_t)worker_stop_socks[1];
  worker_stop_socks[1] = SOCK_ERR;

  return s;
}

/* Closes the Go side's end of a stop socket pair, which lands as EOF on the
 * script's end so its stream_select() or blocking read returns promptly. */
void frankenphp_worker_close_stop_sock(intptr_t s) {
  if (s < 0) {
    return;
  }
  /* A pcntl_fork() child inherits every descriptor of the process, and while
   * it holds a copy of this end closing it lands no EOF: shutting the write
   * direction down sends the FIN regardless. */
#ifdef PHP_WIN32
  shutdown((php_socket_t)s, SD_SEND);
#else
  shutdown((php_socket_t)s, SHUT_WR);
#endif
  frankenphp_worker_close_sock((php_socket_t)s);
}

void frankenphp_update_local_thread_context(bool is_worker) {
  /* A thread that ran a background worker can be recycled into an HTTP or a
   * request thread: reset the TLS so the handle rejects callers again. */
  if (is_background_worker) {
    frankenphp_reset_background_worker();
  }

  is_worker_thread = is_worker;

  /* workers should keep running if the user aborts the connection */
  PG(ignore_user_abort) = is_worker ? 1 : original_user_abort_setting;
}

static bool frankenphp_update_request_context() {
  /* the server context is stored on the go side, still SG(server_context) needs
   * to not be NULL */
  frankenphp_local_server_ctx.thread_index = thread_index;
  SG(server_context) = &frankenphp_local_server_ctx;
  /* status It is not reset by zend engine, set it to 200. */
  SG(sapi_headers).http_response_code = 200;

  struct go_update_request_info_return info =
      go_update_request_info(thread_index, &SG(request_info));

  /* let PHP handle basic auth */
  if (UNEXPECTED(info.r0 != NULL)) {
    php_handle_auth_data(info.r0);
  }

  return info.r1;
}

static void frankenphp_free_request_context() {
  if (SG(request_info).cookie_data != NULL) {
    free(SG(request_info).cookie_data);
    SG(request_info).cookie_data = NULL;
  }

  /* freed via thread.Unpin() */
  SG(request_info).request_method = NULL;
  SG(request_info).query_string = NULL;
  SG(request_info).content_type = NULL;
  SG(request_info).path_translated = NULL;
  SG(request_info).request_uri = NULL;
}

static bool frankenphp_release_super_globals_once() {
  bool released =
      zend_hash_del(&EG(symbol_table), frankenphp_strings.session) == SUCCESS;

  zend_auto_global *auto_global;
  zend_string *_env = ZSTR_KNOWN(ZEND_STR_AUTOGLOBAL_ENV);
  ZEND_HASH_MAP_FOREACH_PTR(CG(auto_globals), auto_global) {
    zval *value;
    if (auto_global->name == _env || !auto_global->auto_global_callback ||
        !(value = zend_hash_find(&EG(symbol_table), auto_global->name))) {
      continue;
    }

    zval *array = value;
    ZVAL_DEREF(array);
    if (Z_TYPE_P(array) == IS_ARRAY &&
        zend_hash_num_elements(Z_ARRVAL_P(array)) == 0) {
      continue;
    }

    /* frankenphp_reset_super_globals() only reimports an existing $_REQUEST */
    zval garbage;
    ZVAL_COPY_VALUE(&garbage, value);
    ZVAL_EMPTY_ARRAY(value);
    zval_ptr_dtor(&garbage);
    released = true;
  }
  ZEND_HASH_FOREACH_END();

  return released;
}

/* Destructors must run before the next client's output is active */
static void frankenphp_release_super_globals() {
  /* a destructor can put data back into a superglobal already released */
  while (frankenphp_release_super_globals_once()) {
  }
}

/* reset all 'auto globals' in worker mode except of $_ENV
 * see: php_hash_environment() */
static void frankenphp_reset_super_globals() {
  zend_try {
    /* only $_FILES needs to be flushed explicitly
     * $_GET, $_POST, $_COOKIE and $_SERVER are flushed on reimport
     * $_ENV is not flushed
     * for more info see: php_startup_auto_globals()
     */
    zval *files = &PG(http_globals)[TRACK_VARS_FILES];
    zval_ptr_dtor_nogc(files);
    memset(files, 0, sizeof(*files));
  }
  zend_end_try();

  zend_auto_global *auto_global;
  zend_string *_env = ZSTR_KNOWN(ZEND_STR_AUTOGLOBAL_ENV);
  zend_string *_server = ZSTR_KNOWN(ZEND_STR_AUTOGLOBAL_SERVER);
  ZEND_HASH_MAP_FOREACH_PTR(CG(auto_globals), auto_global) {
    if (auto_global->name == _env) {
      /* skip $_ENV */
    } else if (auto_global->name == _server) {
      /* always reimport $_SERVER */
      auto_global->armed = auto_global->auto_global_callback(auto_global->name);
    } else if (auto_global->jit) {
      /* JIT globals ($_REQUEST, $GLOBALS) need special handling:
       * - $GLOBALS will always be handled by the application, we skip it
       * For $_REQUEST:
       * - If in symbol_table: re-initialize with current request data
       * - If not: do nothing, it may be armed by jit later */
      if (auto_global->name == ZSTR_KNOWN(ZEND_STR_AUTOGLOBAL_REQUEST) &&
          zend_hash_exists(&EG(symbol_table), auto_global->name)) {
        auto_global->armed =
            auto_global->auto_global_callback(auto_global->name);
      }
    } else if (auto_global->auto_global_callback) {
      /* $_GET, $_POST, $_COOKIE, $_FILES are reimported here */
      auto_global->armed = auto_global->auto_global_callback(auto_global->name);
    } else {
      /* $_SESSION will land here (not an http_global) */
      auto_global->armed = 0;
    }
  }
  ZEND_HASH_FOREACH_END();
}

/* Mirrors php_stream_input_t from ext/standard/php_fopen_wrapper.c */
typedef struct {
  php_stream *body;
  zend_off_t position;
} frankenphp_stream_input;

/* Persistent: a shutdown function may keep a body after the request heap is
 * gone, the script's end frees the bodies themselves */
static void frankenphp_forget_kept_request_bodies(void) {
  if (kept_request_bodies != NULL) {
    zend_hash_destroy(kept_request_bodies);
    pefree(kept_request_bodies, 1);
    kept_request_bodies = NULL;
  }
}

/* Frees the request body unless a php://input stream kept by the application
 * still reads it through a raw pointer. Kept bodies are tracked by resource
 * handle, never reused within a script, and retried at each request end since
 * the application may close the stream later. One scan of the resource list. */
static void frankenphp_release_request_bodies(php_stream *request_body) {
  if (request_body == NULL && kept_request_bodies == NULL) {
    return;
  }

  HashTable referenced;
  zend_hash_init(&referenced, 8, NULL, NULL, 0);
  zend_resource *body_res = NULL;
  zend_resource *res;
  ZEND_HASH_FOREACH_PTR(&EG(regular_list), res) {
    if (res->type != php_file_le_stream()) {
      continue;
    }
    php_stream *stream = (php_stream *)res->ptr;
    if (request_body != NULL && stream == request_body) {
      body_res = res;
    } else if (stream->wrapper == &php_stream_php_wrapper &&
               strcmp(stream->ops->label, "Input") == 0) {
      zend_hash_index_add_empty_element(
          &referenced,
          (zend_ulong)(uintptr_t)((frankenphp_stream_input *)stream->abstract)
              ->body);
    }
  }
  ZEND_HASH_FOREACH_END();

  if (kept_request_bodies != NULL) {
    zend_ulong handle;
    php_stream *kept;
    ZEND_HASH_FOREACH_NUM_KEY_PTR(kept_request_bodies, handle, kept) {
      zend_resource *kept_res =
          zend_hash_index_find_ptr(&EG(regular_list), handle);
      if (kept_res != NULL && kept_res->ptr == kept &&
          zend_hash_index_exists(&referenced, (zend_ulong)(uintptr_t)kept)) {
        continue;
      }
      if (kept_res != NULL && kept_res->ptr == kept) {
        zend_list_delete(kept_res);
      }
      zend_hash_index_del(kept_request_bodies, handle);
    }
    ZEND_HASH_FOREACH_END();

    if (zend_hash_num_elements(kept_request_bodies) == 0) {
      frankenphp_forget_kept_request_bodies();
    }
  }

  if (body_res != NULL) {
    if (zend_hash_index_exists(&referenced,
                               (zend_ulong)(uintptr_t)request_body)) {
      if (kept_request_bodies == NULL) {
        kept_request_bodies = pemalloc(sizeof(HashTable), 1);
        zend_hash_init(kept_request_bodies, 8, NULL, NULL, 1);
      }
      zend_hash_index_add_ptr(kept_request_bodies, body_res->handle,
                              request_body);
    } else {
      zend_list_delete(body_res);
    }
  }

  zend_hash_destroy(&referenced);
}

#ifdef HAVE_PHP_SESSION
/* Reset session state between worker requests, preserving user handlers.
 * Based on php_rshutdown_session_globals() + php_rinit_session_globals(). */
static void frankenphp_reset_session_state(void) {
  if (PS(session_status) == php_session_active) {
    php_session_flush(1);
  }

  if (!Z_ISUNDEF(PS(http_session_vars))) {
    zval_ptr_dtor(&PS(http_session_vars));
    ZVAL_UNDEF(&PS(http_session_vars));
  }

  if (PS(mod_data) || PS(mod_user_implemented)) {
    zend_try { PS(mod)->s_close(&PS(mod_data)); }
    zend_end_try();
  }

  if (PS(id)) {
    zend_string_release_ex(PS(id), 0);
    PS(id) = NULL;
  }

  if (PS(session_vars)) {
    zend_string_release_ex(PS(session_vars), 0);
    PS(session_vars) = NULL;
  }

  /* PS(mod_user_class_name) and PS(mod_user_names) are preserved */

#if PHP_VERSION_ID >= 80300
  if (PS(session_started_filename)) {
    zend_string_release(PS(session_started_filename));
    PS(session_started_filename) = NULL;
    PS(session_started_lineno) = 0;
  }
#endif

  PS(session_status) = php_session_none;
  PS(in_save_handler) = 0;
  PS(set_handler) = 0;
  PS(mod_data) = NULL;
  PS(mod_user_is_open) = 0;
  PS(define_sid) = 1;
}
#endif

/* Adapted from the url_scanner RSHUTDOWN, which isn't exported */
static void frankenphp_reset_url_scanner(url_adapt_state_ex_t *ctx) {
  smart_str_free(&ctx->result);
  smart_str_free(&ctx->buf);
  smart_str_free(&ctx->tag);
  smart_str_free(&ctx->arg);
  smart_str_free(&ctx->attr_val);
  smart_str_free(&ctx->form_app);
  smart_str_free(&ctx->url_app);
  ctx->active = 0;
  ctx->tag_type = 0;
  ctx->attr_type = 0;
}

/* Response state of the standard extension, freed by its RSHUTDOWN */
static void frankenphp_reset_basic_state(void) {
  /* output_add_rewrite_var() and session.use_trans_sid */
  frankenphp_reset_url_scanner(&BG(url_adapt_session_ex));
  frankenphp_reset_url_scanner(&BG(url_adapt_output_ex));
}

static frankenphp_thread_metrics *thread_metrics = NULL;

/* Adapted from php_request_shutdown */
static void frankenphp_worker_request_shutdown() {
  __atomic_store_n(&thread_metrics[thread_index].last_memory_usage,
                   zend_memory_usage(0), __ATOMIC_RELAXED);

  /* Flush all output buffers */
  zend_try { php_output_end_all(); }
  zend_end_try();

  const char **module_name;
  zend_module_entry *module;
  for (module_name = MODULES_TO_RELOAD; *module_name; module_name++) {
    if ((module = zend_hash_str_find_ptr(&module_registry, *module_name,
                                         strlen(*module_name)))) {
      module->request_shutdown_func(module->type, module->module_number);
    }
  }

#ifdef HAVE_PHP_SESSION
  /* A session writes its ID to SID, whoever defined it: emptied rather than
   * deleted, runtime caches may still point to it */
  if (PS(id) != NULL) {
    zval *sid = zend_get_constant_str(ZEND_STRL("SID"));
    if (sid != NULL) {
      zval_ptr_dtor(sid);
      ZVAL_EMPTY_STRING(sid);
    }
  }

  frankenphp_reset_session_state();
#endif

  /* Shutdown output layer (send the set HTTP headers, cleanup output handlers,
   * etc.) */
  zend_try { php_output_deactivate(); }
  zend_end_try();
  frankenphp_reset_basic_state();

  /* sapi_deactivate() drops the request body stream without closing it, it
   * would otherwise stay open until the worker script ends */
  php_stream *request_body = SG(request_info).request_body;

  /* SAPI related shutdown (free stuff) */
  zend_try { sapi_deactivate(); }
  zend_end_try();
#if PHP_VERSION_ID < 80600
  /* sapi_deactivate() frees these without clearing them (fixed in PHP 8.6),
   * php_request_shutdown() would free them again when the worker script ends */
  SG(request_info).content_type_dup = NULL;
  SG(request_info).current_user = NULL;
  SG(request_info).current_user_length = 0;
#endif
  frankenphp_release_request_bodies(request_body);
  frankenphp_free_request_context();

  if (prepared_env != NULL) {
    zend_hash_release(prepared_env);
    prepared_env = NULL;
  }

  zend_set_memory_limit(PG(memory_limit));
}

// shutdown the dummy request that starts the worker script
bool frankenphp_shutdown_dummy_request(void) {
  if (SG(server_context) == NULL) {
    return false;
  }

  worker_env = prepared_env;
  prepared_env = NULL;
  frankenphp_worker_request_shutdown();

  return true;
}

/* Copies what tells a worker which one it is into ht: only that, the rest of
 * the worker's env must not pass for something of the request */
static void frankenphp_copy_worker_identity(HashTable *ht) {
  static const char *const names[] = {"FRANKENPHP_WORKER",
                                      "FRANKENPHP_WORKER_NAME"};
  if (worker_env == NULL) {
    return;
  }

  for (size_t i = 0; i < sizeof(names) / sizeof(names[0]); i++) {
    zval *value = zend_hash_str_find(worker_env, names[i], strlen(names[i]));
    if (value != NULL) {
      Z_TRY_ADDREF_P(value);
      zend_hash_str_update(ht, names[i], strlen(names[i]), value);
    }
  }
}

/* Copies worker_env then prepared_env into ht, the latter wins */
static void frankenphp_copy_prepared_env(HashTable *ht) {
  if (worker_env != NULL) {
    zend_hash_copy(ht, worker_env, (copy_ctor_func_t)zval_add_ref);
  }
  if (prepared_env != NULL) {
    zend_hash_copy(ht, prepared_env, (copy_ctor_func_t)zval_add_ref);
  }
}

void get_full_env(zval *track_vars_array) {
  HashTable *ht = Z_ARR_P(track_vars_array);
  if (EXPECTED(zend_hash_num_elements(ht) == 0)) {
    HashTable *dup = zend_array_dup(main_thread_env);
    zend_array_release(ht);
    ZVAL_ARR(track_vars_array, dup);
    ht = dup;
  } else {
    zend_hash_extend(ht, zend_hash_num_elements(main_thread_env), 0);
    zend_hash_copy(ht, main_thread_env, NULL);
  }

  /* $_ENV outlives worker requests, it must not capture the env of the
   * request that first used it */
  HashTable *env = worker_env != NULL ? worker_env : prepared_env;
  if (env != NULL) {
    zend_hash_copy(ht, env, (copy_ctor_func_t)zval_add_ref);
  }
}

/* Adapted from php_request_startup() */
static int frankenphp_worker_request_startup() {
  int retval = SUCCESS;

  /* Use the default error handler while parsing the worker request */
  zval orig_user_error_handler;
  ZVAL_COPY_VALUE(&orig_user_error_handler, &EG(user_error_handler));
  ZVAL_UNDEF(&EG(user_error_handler));

  bool request_has_no_body = frankenphp_update_request_context();

  zend_try {
    php_output_activate();

    /* initialize global variables */
    PG(header_is_being_sent) = 0;
    PG(connection_status) = PHP_CONNECTION_NORMAL;

    /* Keep the current execution context */
    sapi_activate();
    /* Optimization: skip sapi_deactivate()'s post-body drain CGO round-trip on
     * bodyless requests */
    if (request_has_no_body) {
      SG(post_read) = true;
    }

#ifdef ZEND_MAX_EXECUTION_TIMERS
    /* the worker script's php_request_startup() already installed the timeout
     * handler */
    if (PG(max_input_time) == -1) {
      zend_set_timeout(EG(timeout_seconds), 0);
    } else {
      zend_set_timeout(PG(max_input_time), 0);
    }
#endif

    if (PG(expose_php)) {
      sapi_add_header(SAPI_PHP_VERSION_HEADER,
                      sizeof(SAPI_PHP_VERSION_HEADER) - 1, 1);
    }

    /* PG(output_handler) is a char* before PHP 8.6, a zend_string* since */
#if PHP_VERSION_ID < 80600
    if (PG(output_handler) && PG(output_handler)[0]) {
      zval oh;

      ZVAL_STRING(&oh, PG(output_handler));
#else
    if (PG(output_handler) && ZSTR_LEN(PG(output_handler))) {
      zval oh;

      ZVAL_STR(&oh, zend_string_dup(PG(output_handler), false));
#endif
      php_output_start_user(&oh, 0, PHP_OUTPUT_HANDLER_STDFLAGS);
      zval_ptr_dtor(&oh);
    } else if (PG(output_buffering)) {
      php_output_start_user(NULL,
                            PG(output_buffering) > 1 ? PG(output_buffering) : 0,
                            PHP_OUTPUT_HANDLER_STDFLAGS);
    } else if (PG(implicit_flush)) {
      php_output_set_implicit_flush(1);
    }

    frankenphp_reset_super_globals();

    const char **module_name;
    zend_module_entry *module;
    for (module_name = MODULES_TO_RELOAD; *module_name; module_name++) {
      if ((module = zend_hash_str_find_ptr(&module_registry, *module_name,
                                           strlen(*module_name))) &&
          module->request_startup_func) {
        module->request_startup_func(module->type, module->module_number);
      }
    }
  }
  zend_catch { retval = FAILURE; }
  zend_end_try();

  /* Restore the original user error handler */
  ZVAL_COPY_VALUE(&EG(user_error_handler), &orig_user_error_handler);

  SG(sapi_started) = 1;

  return retval;
}

PHP_FUNCTION(frankenphp_finish_request) { /* {{{ */
  ZEND_PARSE_PARAMETERS_NONE();

  uintptr_t idx = frankenphp_thread_index();
  if (go_is_context_done(idx)) {
    RETURN_FALSE;
  }

  php_output_end_all();
  php_header();

  go_frankenphp_finish_php_request(idx);

  RETURN_TRUE;
} /* }}} */

/* {{{ Sandboxed putenv() that never mutates the process-global OS environment.
 * Writes land only in the thread-local sandboxed_env, so a secret passed to
 * putenv() by one request cannot leak to the Go/Caddy side, to child processes
 * (proc_open, exec, ...), or to other threads. */
PHP_FUNCTION(frankenphp_putenv) {
  char *setting;
  size_t setting_len;

  ZEND_PARSE_PARAMETERS_START(1, 1)
  Z_PARAM_STRING(setting, setting_len)
  ZEND_PARSE_PARAMETERS_END();

  if (setting_len == 0 || setting[0] == '=') {
    zend_argument_value_error(1, "must have a valid syntax");
    RETURN_THROWS();
  }

  if (sandboxed_env == NULL) {
    sandboxed_env = zend_new_array(0);
  }

  /* cut at null byte to stay consistent with regular putenv */
  char *null_pos = memchr(setting, '\0', setting_len);
  if (null_pos != NULL) {
    setting_len = null_pos - setting;
  }

  /* cut the string at the first '=' */
  char *eq_pos = memchr(setting, '=', setting_len);

  /* no '=' found, delete the variable */
  if (eq_pos == NULL) {
    zval unset;
    ZVAL_NULL(&unset);
    zend_hash_str_update(sandboxed_env, setting, setting_len, &unset);

    RETURN_TRUE;
  }

  size_t name_len = eq_pos - setting;
  size_t value_len =
      (setting_len > name_len + 1) ? (setting_len - name_len - 1) : 0;
  zval val = {0};
  ZVAL_STRINGL(&val, eq_pos + 1, value_len);
  zend_hash_str_update(sandboxed_env, setting, name_len, &val);

  RETURN_TRUE;
} /* }}} */

/* getenv() lookup, the first layer holding the name wins. Returns an IS_NULL
 * zval for a variable unset by putenv(). */
static inline zval *frankenphp_lookup_env(const char *name, size_t name_len) {
  HashTable *layers[] = {sandboxed_env, prepared_env, worker_env,
                         main_thread_env};
  for (size_t i = 0; i < sizeof(layers) / sizeof(layers[0]); i++) {
    if (layers[i] != NULL) {
      zval *env_val = zend_hash_str_find(layers[i], name, name_len);
      if (env_val != NULL) {
        return env_val;
      }
    }
  }

  return NULL;
}

/* Returns a fresh copy of the full environment, merging the layers above. */
static inline HashTable *frankenphp_dup_env(void) {
  HashTable *env = zend_array_dup(main_thread_env);
  frankenphp_copy_prepared_env(env);

  if (sandboxed_env != NULL) {
    zend_string *key;
    zval *val;
    ZEND_HASH_FOREACH_STR_KEY_VAL(sandboxed_env, key, val) {
      if (Z_TYPE_P(val) == IS_NULL) {
        zend_hash_del(env, key);
      } else {
        Z_TRY_ADDREF_P(val);
        zend_hash_update(env, key, val);
      }
    }
    ZEND_HASH_FOREACH_END();
  }

  return env;
}

/* {{{ Get the env from the sandboxed environment */
PHP_FUNCTION(frankenphp_getenv) {
  zend_string *name = NULL;
  bool local_only = 0;

  ZEND_PARSE_PARAMETERS_START(0, 2)
  Z_PARAM_OPTIONAL
  Z_PARAM_STR_OR_NULL(name)
  Z_PARAM_BOOL(local_only)
  ZEND_PARSE_PARAMETERS_END();

  if (!name) {
    RETURN_ARR(frankenphp_dup_env());
    return;
  }

  zval *env_val = frankenphp_lookup_env(ZSTR_VAL(name), ZSTR_LEN(name));
  if (env_val && Z_TYPE_P(env_val) == IS_STRING) {
    /* the optimizer types getenv() as returning a fresh string, which JIT
     * code frees without checking the refcount */
    RETVAL_STR(zend_string_dup(Z_STR_P(env_val), 0));
  } else {
    RETVAL_FALSE;
  }
} /* }}} */

/* {{{ Fetch all HTTP request headers */
PHP_FUNCTION(frankenphp_request_headers) {
  ZEND_PARSE_PARAMETERS_NONE();

  struct go_apache_request_headers_return headers =
      go_apache_request_headers(frankenphp_thread_index());

  array_init_size(return_value, headers.r1);

  for (size_t i = 0; i < headers.r1; i++) {
    go_string key = headers.r0[i * 2];
    go_string val = headers.r0[(i * 2) + 1];

    add_assoc_stringl_ex(return_value, key.data, key.len, val.data, val.len);
  }
}
/* }}} */

/* add_response_header and apache_response_headers are copied from
 * https://github.com/php/php-src/blob/master/sapi/cli/php_cli_server.c
 * Copyright (c) The PHP Group
 * Licensed under The PHP License
 * Original authors: Moriyoshi Koizumi <moriyoshi@php.net> and Xinchen Hui
 * <laruence@php.net>
 */
static void add_response_header(sapi_header_struct *h,
                                zval *return_value) /* {{{ */
{
  if (h->header_len > 0) {
    char *s;
    size_t len = 0;
    ALLOCA_FLAG(use_heap)

    char *p = strchr(h->header, ':');
    if (NULL != p) {
      len = p - h->header;
    }
    if (len > 0) {
      while (len != 0 &&
             (h->header[len - 1] == ' ' || h->header[len - 1] == '\t')) {
        len--;
      }
      if (len) {
        s = do_alloca(len + 1, use_heap);
        memcpy(s, h->header, len);
        s[len] = 0;
        do {
          p++;
        } while (*p == ' ' || *p == '\t');
        add_assoc_stringl_ex(return_value, s, len, p,
                             h->header_len - (p - h->header));
        free_alloca(s, use_heap);
      }
    }
  }
}
/* }}} */

PHP_FUNCTION(frankenphp_response_headers) /* {{{ */
{
  ZEND_PARSE_PARAMETERS_NONE();

  array_init(return_value);
  zend_llist_apply_with_argument(
      &SG(sapi_headers).headers,
      (llist_apply_with_arg_func_t)add_response_header, return_value);
}
/* }}} */

PHP_FUNCTION(frankenphp_handle_request) {
  zend_fcall_info fci;
  zend_fcall_info_cache fcc;

  ZEND_PARSE_PARAMETERS_START(1, 1)
  Z_PARAM_FUNC(fci, fcc)
  ZEND_PARSE_PARAMETERS_END();

  if (!is_worker_thread) {
    /* not a worker, throw an error */
    zend_throw_exception(
        spl_ce_RuntimeException,
        "frankenphp_handle_request() called while not in worker mode", 0);
    RETURN_THROWS();
  }

  if (is_background_worker) {
    /* background workers never receive HTTP requests */
    zend_throw_exception(
        spl_ce_RuntimeException,
        "frankenphp_handle_request() cannot be called from a background worker",
        0);
    RETURN_THROWS();
  }

next_request:
  frankenphp_release_super_globals();
  if (EG(exception)) {
    RETURN_THROWS();
  }

#ifdef ZEND_MAX_EXECUTION_TIMERS
  /* Disable timeouts while waiting for a request to handle */
  zend_unset_timeout();
#endif

  zval handler_parameters = {0};
  bool has_request = go_frankenphp_worker_handle_request_start(
      thread_index, &handler_parameters);
  /* Startup also runs when shutting down, to keep sapi_activate() and
   * sapi_deactivate() balanced for the code after the worker loop */
  if (frankenphp_worker_request_startup() == FAILURE) {
    /* The engine can't run userland code after a caught bailout, end the
     * script so the pending request gets closed */
    zend_bailout();
  }

  if (!has_request) {
    /* Shutting down */
    RETURN_FALSE;
  }

  /* a request rejected while it started (body over the limit) is already
   * answered: returning would run the script's loop body for it */
  if (UNEXPECTED(go_is_context_done(thread_index))) {
    frankenphp_worker_request_shutdown();
    go_frankenphp_finish_worker_request(thread_index, NULL);
    zval_ptr_dtor(&handler_parameters);
    goto next_request;
  }

#ifdef ZEND_MAX_EXECUTION_TIMERS
  /*
   * Reset default timeout
   */
  if (PG(max_input_time) != -1) {
#if PHP_VERSION_ID < 80600
    zend_set_timeout(INI_INT("max_execution_time"), 0);
#else
    zend_set_timeout(zend_ini_long_literal("max_execution_time"), 0);
#endif
  }
#endif

  /* Call the PHP func passed to frankenphp_handle_request() */
  zval retval = {0};
  zval *callback_ret = NULL;

  fci.size = sizeof fci;
  fci.retval = &retval;
  fci.params = Z_ISUNDEF(handler_parameters) ? NULL : &handler_parameters;
  fci.param_count = Z_ISUNDEF(handler_parameters) ? 0 : 1;

  if (zend_call_function(&fci, &fcc) == SUCCESS && Z_TYPE(retval) != IS_UNDEF) {
    callback_ret = &retval;

    /* pass NULL instead of the NULL zval as return value */
    if (Z_TYPE(retval) == IS_NULL) {
      callback_ret = NULL;
    }
  }

  /*
   * If an exception occurred, print the message to the client before
   * closing the connection.
   */
  if (EG(exception)) {
    if (!zend_is_unwind_exit(EG(exception)) &&
        !zend_is_graceful_exit(EG(exception))) {
      /* the worker survives the exception: it must not exit with 255 later */
      int exit_status = EG(exit_status);
      zend_exception_error(EG(exception), E_ERROR);
      EG(exit_status) = exit_status;
    } else {
      /* exit() will jump directly to after php_execute_script */
      zend_bailout();
    }
  }

#ifndef PHP_WIN32
  if (UNEXPECTED(is_forked_child)) {
    _exit(EG(exit_status));
  }
#endif

  frankenphp_worker_request_shutdown();
  go_frankenphp_finish_worker_request(thread_index, callback_ret);
  zval_ptr_dtor(&handler_parameters);
  if (callback_ret != NULL) {
    zval_ptr_dtor(&retval);
  }

  RETURN_TRUE;
}

PHP_FUNCTION(headers_send) {
  zend_long response_code = 200;

  ZEND_PARSE_PARAMETERS_START(0, 1)
  Z_PARAM_OPTIONAL
  Z_PARAM_LONG(response_code)
  ZEND_PARSE_PARAMETERS_END();

  int previous_status_code = SG(sapi_headers).http_response_code;
  SG(sapi_headers).http_response_code = response_code;

  if (response_code >= 100 && response_code < 200) {
    int ret = sapi_module.send_headers(&SG(sapi_headers));
    SG(sapi_headers).http_response_code = previous_status_code;

    RETURN_LONG(ret);
  }

  RETURN_LONG(sapi_send_headers());
}

PHP_FUNCTION(mercure_publish) {
  zval *topics;
  zend_string *data = NULL, *id = NULL, *type = NULL;
  zend_bool private = 0;
  zend_long retry = 0;
  bool retry_is_null = 1;

  ZEND_PARSE_PARAMETERS_START(1, 6)
  Z_PARAM_ZVAL(topics)
  Z_PARAM_OPTIONAL
  Z_PARAM_STR_OR_NULL(data)
  Z_PARAM_BOOL(private)
  Z_PARAM_STR_OR_NULL(id)
  Z_PARAM_STR_OR_NULL(type)
  Z_PARAM_LONG_OR_NULL(retry, retry_is_null)
  ZEND_PARSE_PARAMETERS_END();

  if (Z_TYPE_P(topics) != IS_ARRAY && Z_TYPE_P(topics) != IS_STRING) {
    zend_argument_type_error(1, "must be of type array|string");
    RETURN_THROWS();
  }

  if (Z_TYPE_P(topics) == IS_ARRAY) {
    zval *topic;
    ZEND_HASH_FOREACH_VAL(Z_ARRVAL_P(topics), topic) {
      ZVAL_DEREF(topic);
      if (Z_TYPE_P(topic) != IS_STRING) {
        zend_argument_type_error(1, "must only contain strings, %s given",
                                 zend_zval_type_name(topic));
        RETURN_THROWS();
      }
    }
    ZEND_HASH_FOREACH_END();
  }

  /* The protocol only allows digits in the "retry" field. */
  if (retry < 0) {
    zend_argument_value_error(6, "must be greater than or equal to 0");
    RETURN_THROWS();
  }

  struct go_mercure_publish_return result = go_mercure_publish(
      frankenphp_thread_index(), topics, data, private, id, type, retry);

  switch (result.r2) {
  case FRANKENPHP_MERCURE_OK:
    RETURN_STR(result.r0);
  case FRANKENPHP_MERCURE_NO_HUB:
    zend_throw_exception(spl_ce_RuntimeException, "No Mercure hub configured",
                         0);
    RETURN_THROWS();
  case FRANKENPHP_MERCURE_INVALID_UPDATE:
    zend_argument_value_error(result.r3, "%s", result.r1);
    free(result.r1);
    RETURN_THROWS();
  case FRANKENPHP_MERCURE_PUBLISH_FAILED:
    zend_throw_exception_ex(spl_ce_RuntimeException, 0, "Publish failed: %s",
                            result.r1);
    free(result.r1);
    RETURN_THROWS();
  case FRANKENPHP_MERCURE_UNSUPPORTED:
    zend_throw_exception(spl_ce_RuntimeException,
                         "FrankenPHP not built with Mercure support", 0);
    RETURN_THROWS();
  }
}

PHP_FUNCTION(frankenphp_log) {
  zend_string *message = NULL;
  zend_long level = 0;
  zval *context = NULL;

  ZEND_PARSE_PARAMETERS_START(1, 3)
  Z_PARAM_STR(message)
  Z_PARAM_OPTIONAL
  Z_PARAM_LONG(level)
  Z_PARAM_ARRAY(context)
  ZEND_PARSE_PARAMETERS_END();

  char *ret = NULL;
  ret = go_log_attrs(frankenphp_thread_index(), message, level, context);
  if (ret != NULL) {
    zend_throw_exception(spl_ce_RuntimeException, ret, 0);
    free(ret);
    RETURN_THROWS();
  }
}

#if FRANKENPHP_OPCACHE_RESTART_HOOK
static void frankenphp_opcache_restart_hook(int reason) {
  go_opcache_restart_scheduled(reason);
}
#endif

/* Handles of FrankenPHP: objects a script waits on. They implement
 * Io\Poll\Handle, so an Io\Poll\Context waits on them next to the script's
 * own handles; the interface is a marker. On PHP 8.6 the contract is the three
 * hooks below, and the descriptor never reaches userland. Before 8.6 the
 * context is the one of symfony/polyfill-io-poll, which takes getStream(), and
 * the same hooks carry the object's lifetime. */
#if PHP_VERSION_ID >= 80600
#include <php_poll.h>
typedef php_poll_handle_object frankenphp_handle_obj;
typedef php_poll_handle_ops frankenphp_handle_ops;
#define FRANKENPHP_HANDLE_OF(zobj) PHP_POLL_HANDLE_OBJ_FROM_ZOBJ(zobj)
#else
typedef struct frankenphp_handle_obj frankenphp_handle_obj;
typedef struct {
  php_socket_t (*get_fd)(frankenphp_handle_obj *handle);
  int (*is_valid)(frankenphp_handle_obj *handle);
  void (*cleanup)(frankenphp_handle_obj *handle);
} frankenphp_handle_ops;
struct frankenphp_handle_obj {
  frankenphp_handle_ops *ops;
  void *handle_data;
  zend_object std;
};
#define FRANKENPHP_HANDLE_OF(zobj)                                             \
  ((frankenphp_handle_obj *)((char *)(zobj) -                                  \
                             offsetof(frankenphp_handle_obj, std)))
#endif

/* The state a handle carries, NULL when it needs none. */
#define FRANKENPHP_HANDLE_DATA(zthis)                                          \
  (FRANKENPHP_HANDLE_OF(Z_OBJ_P(zthis))->handle_data)

static zend_object_handlers frankenphp_handle_obj_handlers;

static zend_object *frankenphp_handle_obj_create(zend_class_entry *ce,
                                                 frankenphp_handle_ops *ops) {
#if PHP_VERSION_ID >= 80600
  frankenphp_handle_obj *obj =
      php_poll_handle_object_create(sizeof(*obj), ce, ops);
#else
  frankenphp_handle_obj *obj = zend_object_alloc(sizeof(*obj), ce);

  zend_object_std_init(&obj->std, ce);
  object_properties_init(&obj->std, ce);
  obj->ops = ops;
  obj->handle_data = NULL;
#endif
  obj->std.handlers = &frankenphp_handle_obj_handlers;

  return &obj->std;
}

static void frankenphp_handle_obj_free(zend_object *object) {
  frankenphp_handle_obj *obj = FRANKENPHP_HANDLE_OF(object);

  if (obj->ops != NULL && obj->ops->cleanup != NULL) {
    obj->ops->cleanup(obj);
  }
  zend_object_std_dtor(&obj->std);
}

/* Declares Io\Poll\Handle on a handle class: the interface accepts internal
 * classes only. PHP 8.6 brings it with the poll API, below it FrankenPHP
 * declares it, and the classmap-autoloaded declaration of
 * symfony/polyfill-io-poll then never loads. */
static void frankenphp_handle_implements_poll(zend_class_entry *ce) {
  zend_class_entry *poll_handle_ce = zend_hash_str_find_ptr(
      CG(class_table), "io\\poll\\handle", sizeof("io\\poll\\handle") - 1);

#if PHP_VERSION_ID < 80600
  if (poll_handle_ce == NULL) {
    zend_class_entry poll_handle;
    INIT_NS_CLASS_ENTRY(poll_handle, "Io\\Poll", "Handle", NULL);
    poll_handle_ce = zend_register_internal_interface(&poll_handle);
  }
#endif

  if (poll_handle_ce != NULL) {
    zend_class_implements(ce, 1, poll_handle_ce);
  }
}

/* The socket of the current background worker, invalid outside one and
 * once the thread let it go. */
static php_socket_t
frankenphp_worker_handle_get_fd(frankenphp_handle_obj *handle) {
  (void)handle;

  return is_background_worker ? worker_stop_socks[0] : SOCK_ERR;
}

static int frankenphp_worker_handle_is_valid(frankenphp_handle_obj *handle) {
  return frankenphp_worker_handle_get_fd(handle) != SOCK_ERR;
}

/* Releases the stream the script took. */
static void frankenphp_worker_handle_cleanup(frankenphp_handle_obj *handle) {
  if (handle->handle_data == NULL) {
    return;
  }

  zend_list_delete(handle->handle_data);
  handle->handle_data = NULL;
}

static frankenphp_handle_ops frankenphp_worker_handle_poll_ops = {
    .get_fd = frankenphp_worker_handle_get_fd,
    .is_valid = frankenphp_worker_handle_is_valid,
    .cleanup = frankenphp_worker_handle_cleanup,
};

static zend_class_entry *frankenphp_background_worker_ce;

static zend_object *frankenphp_worker_handle_new(zend_class_entry *ce) {
  return frankenphp_handle_obj_create(ce, &frankenphp_worker_handle_poll_ops);
}

/* The stream of BackgroundWorker::getStream() is there to be waited on: it
 * hands the worker's socket to stream_select() and to the pollers of event
 * loops, reads return nothing at once and consume nothing, and it is not
 * writable. The socket belongs to the thread and outlives the stream. */
static ssize_t frankenphp_worker_stream_read(php_stream *stream, char *buf,
                                             size_t count) {
  (void)stream;
  (void)buf;
  (void)count;

  return 0;
}

static int frankenphp_worker_stream_close(php_stream *stream,
                                          int close_handle) {
  (void)stream;
  (void)close_handle;

  return 0;
}

static int frankenphp_worker_stream_cast(php_stream *stream, int castas,
                                         void **ret) {
  (void)stream;
  if (castas != PHP_STREAM_AS_FD_FOR_SELECT
#ifdef PHP_STREAM_AS_FD_FOR_POLL
      && castas != PHP_STREAM_AS_FD_FOR_POLL
#endif
  ) {
    return FAILURE;
  }
  if (!is_background_worker || worker_stop_socks[0] == SOCK_ERR) {
    return FAILURE;
  }
  if (ret != NULL) {
    *(php_socket_t *)ret = worker_stop_socks[0];
  }

  return SUCCESS;
}

/* no write: the stream is not writable */
static const php_stream_ops frankenphp_worker_stream_ops = {
    NULL,
    frankenphp_worker_stream_read,
    frankenphp_worker_stream_close,
    NULL,
    "FrankenPHP background worker",
    NULL,
    frankenphp_worker_stream_cast,
    NULL,
    NULL,
};

/* Objects only come from current(), but they live as long as something holds
 * them: every method checks the thread it runs on. */
static bool frankenphp_worker_handle_usable(void) {
  if (is_background_worker && worker_stop_socks[0] != SOCK_ERR) {
    return true;
  }

  zend_throw_exception(
      spl_ce_LogicException,
      "FrankenPHP\\BackgroundWorker can only be used from a background worker",
      0);

  return false;
}

ZEND_METHOD(FrankenPHP_BackgroundWorker, __construct) {
  zend_throw_error(NULL, "Cannot directly construct FrankenPHP\\"
                         "BackgroundWorker, use BackgroundWorker::current()");
}

/* The worker of the calling thread, the same object for the whole run. It marks
 * nothing: the bootstrap can read what it needs and prepare before ready(). */
ZEND_METHOD(FrankenPHP_BackgroundWorker, current) {
  ZEND_PARSE_PARAMETERS_NONE();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }

  if (worker_current == NULL) {
    object_init_ex(return_value, frankenphp_background_worker_ce);
    /* the thread owns this reference: without it, a destructor run by the
     * garbage collector could be handed an object about to be freed */
    worker_current = Z_OBJ_P(return_value);
  }

  RETURN_OBJ_COPY(worker_current);
}

/* The run is over, its destructors included. */
static PHP_RSHUTDOWN_FUNCTION(frankenphp) {
  if (worker_current != NULL) {
    zend_object *worker = worker_current;
    worker_current = NULL;
    OBJ_RELEASE(worker);
  }

  return SUCCESS;
}

ZEND_METHOD(FrankenPHP_BackgroundWorker, getName) {
  ZEND_PARSE_PARAMETERS_NONE();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }

  struct go_frankenphp_worker_name_return name =
      go_frankenphp_worker_name(frankenphp_thread_index());
  RETVAL_STRINGL(name.r0, name.r1);
  free(name.r0);
}

/* The ready point of a background worker, the analog of the first
 * frankenphp_handle_request() of an HTTP worker: the server start waits for
 * it, and later calls do nothing. */
ZEND_METHOD(FrankenPHP_BackgroundWorker, ready) {
  ZEND_PARSE_PARAMETERS_NONE();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }
  /* The run hit a force-kill or max_execution_time in the call before this one:
   * it ends at the next opcode that looks, unless zend_unset_timeout() takes
   * that back below. */
  if (worker_ready || frankenphp_atomic_bool_load(&EG(timed_out))) {
    return;
  }

  /* refused while a declared vars namespace has no snapshot of this run */
  char *error =
      go_frankenphp_background_worker_ready(frankenphp_thread_index());
  if (error != NULL) {
    zend_throw_exception(spl_ce_LogicException, error, 0);
    free(error);
    RETURN_THROWS();
  }
  worker_ready = true;
  /* The bootstrap ran under max_execution_time like any request, what comes
   * next has no time limit, like the CLI. Nothing re-arms the timer past this
   * point. */
  zend_unset_timeout();
}

/* False once FrankenPHP drains the worker, on shutdown, reboot or restart,
 * and from then on: a query, valid before ready() too. */
ZEND_METHOD(FrankenPHP_BackgroundWorker, isRunning) {
  ZEND_PARSE_PARAMETERS_NONE();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }

  RETURN_BOOL(
      go_frankenphp_background_worker_running(frankenphp_thread_index()));
}

/* Waits for the handle to become readable, which is FrankenPHP needing the
 * script, its drain included: timeout_ms at most, without a limit when
 * negative. */
static void frankenphp_worker_handle_wait(int64_t timeout_ms) {
  int64_t deadline = timeout_ms < 0 ? -1 : frankenphp_now_ms() + timeout_ms;
  while (!frankenphp_atomic_bool_load(&EG(timed_out))) {
    int slice = FRANKENPHP_WAIT_SLICE_MS;
    if (deadline >= 0) {
      int64_t remaining = deadline - frankenphp_now_ms();
      if (remaining <= 0) {
        return;
      }
      if (remaining < slice) {
        slice = (int)remaining;
      }
    }
    int n = php_pollfd_for_ms(worker_stop_socks[0], PHP_POLLREADABLE, slice);
    if (n > 0 || (n < 0 && php_socket_errno() != EINTR)) {
      /* readable, or broken: the caller tells which */
      return;
    }
  }
}

/* Sleeps until FrankenPHP needs the script, or the timeout in seconds passes,
 * without a limit when null, then returns isRunning(). It consumes nothing,
 * and is valid before ready() too. */
ZEND_METHOD(FrankenPHP_BackgroundWorker, wait) {
  double timeout = 0;
  bool timeout_is_null = true;
  ZEND_PARSE_PARAMETERS_START(0, 1)
  Z_PARAM_OPTIONAL
  Z_PARAM_DOUBLE_OR_NULL(timeout, timeout_is_null)
  ZEND_PARSE_PARAMETERS_END();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }
  if (!timeout_is_null && (zend_isnan(timeout) || timeout < 0)) {
    zend_argument_value_error(1, "must be greater than or equal to 0");
    RETURN_THROWS();
  }

  /* 0 never waits; null, or past what a deadline holds, infinity included,
   * waits until FrankenPHP needs the script */
  if (timeout_is_null || timeout > 0) {
    int64_t timeout_ms = -1;
    if (!timeout_is_null && timeout * 1000 < (double)(INT64_MAX / 2)) {
      /* a wait shorter than the clock's grain still waits */
      timeout_ms = timeout < 0.001 ? 1 : (int64_t)(timeout * 1000);
    }
    frankenphp_worker_handle_wait(timeout_ms);
  }

  RETURN_BOOL(
      go_frankenphp_background_worker_running(frankenphp_thread_index()));
}

/* The stream to hand to stream_select() or to an event loop: the same
 * resource until the script closes it, so asking for it in a loop does not
 * grow the resource list of a run that never ends. */
ZEND_METHOD(FrankenPHP_BackgroundWorker, getStream) {
  ZEND_PARSE_PARAMETERS_NONE();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }

  frankenphp_handle_obj *handle = FRANKENPHP_HANDLE_OF(Z_OBJ_P(ZEND_THIS));
  if (handle->handle_data != NULL) {
    zend_resource *cached = handle->handle_data;
    if (cached->type == php_file_le_stream()) {
      GC_ADDREF(cached);
      RETURN_RES(cached);
    }
    /* closed by the script: drop the handle's ref */
    zend_list_delete(cached);
    handle->handle_data = NULL;
  }

  php_stream *stream =
      php_stream_alloc(&frankenphp_worker_stream_ops, NULL, NULL, "r");

  php_stream_to_zval(stream, return_value);
  handle->handle_data = Z_RES_P(return_value);
  GC_ADDREF(Z_RES_P(return_value));
}

/* Shared vars of background workers, see BackgroundWorker::setVars() and
 * FrankenPHP\get_vars(): the persistent tables live in slots owned by the
 * Go side, which copies and frees them through these helpers. */
void frankenphp_vars_to_request(zval *return_value, HashTable *table) {
  zval persistent;
  ZVAL_ARR(&persistent, table);

  /* the writer checked the tree against its own memory_limit, not ours */
  size_t size;
  if (!persistent_zval_fits_request(&persistent, &size)) {
    ZVAL_NULL(return_value);
    zend_throw_exception_ex(spl_ce_RuntimeException, 0,
                            "FrankenPHP: the values to copy take %zu bytes, "
                            "more than what is left of memory_limit",
                            size);

    return;
  }

  persistent_zval_to_request(return_value, &persistent);
}

void frankenphp_vars_free(HashTable *table) {
  zval persistent;
  ZVAL_ARR(&persistent, table);
  persistent_zval_free(&persistent);
}

/* Lets go of a reference on a snapshot. Its slot holds one and so does each
 * reader while it copies the table, on a count only touched atomically: the
 * last to let go frees the snapshot, with no lock and no call into the Go
 * side. */
void frankenphp_vars_release(HashTable *table) {
  if (__atomic_sub_fetch(&table->gc.refcount, 1, __ATOMIC_SEQ_CST) == 0) {
    frankenphp_vars_free(table);
  }
}

ZEND_METHOD(FrankenPHP_BackgroundWorker, getNamespaces) {
  ZEND_PARSE_PARAMETERS_NONE();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }

  go_frankenphp_worker_namespaces(frankenphp_thread_index(), return_value);
}

ZEND_METHOD(FrankenPHP_BackgroundWorker, setVars) {
  zend_string *namespace;
  zval *vars;
  ZEND_PARSE_PARAMETERS_START(2, 2)
  Z_PARAM_STR(namespace)
  Z_PARAM_ARRAY(vars)
  ZEND_PARSE_PARAMETERS_END();

  if (!frankenphp_worker_handle_usable()) {
    RETURN_THROWS();
  }

  /* validate the whole tree first: persist and free recurse without a
   * guard of their own */
  const char *invalid = persistent_zval_invalid(vars);
  if (invalid != NULL) {
    zend_value_error("FrankenPHP\\BackgroundWorker::setVars(): %s", invalid);
    RETURN_THROWS();
  }

  zval persistent;
  persistent_zval_persist(&persistent, vars);

  HashTable *old = NULL;
  char *error =
      go_frankenphp_set_vars(frankenphp_thread_index(), ZSTR_VAL(namespace),
                             ZSTR_LEN(namespace), Z_ARRVAL(persistent), &old);
  if (error != NULL) {
    frankenphp_vars_free(Z_ARRVAL(persistent));
    zend_throw_exception(spl_ce_LogicException, error, 0);
    free(error);
    RETURN_THROWS();
  }
  if (old != NULL) {
    frankenphp_vars_release(old);
  }
}

PHP_FUNCTION(FrankenPHP_get_vars) {
  zend_string *namespace;
  ZEND_PARSE_PARAMETERS_START(1, 1)
  Z_PARAM_STR(namespace)
  ZEND_PARSE_PARAMETERS_END();

  HashTable *table = NULL;
  struct go_frankenphp_get_vars_return found =
      go_frankenphp_get_vars(frankenphp_thread_index(), ZSTR_VAL(namespace),
                             ZSTR_LEN(namespace), &table);
  if (found.r0 != NULL) {
    zend_throw_exception(found.r1 ? spl_ce_LogicException
                                  : spl_ce_RuntimeException,
                         found.r0, 0);
    free(found.r0);
    RETURN_THROWS();
  }

  /* the copy may bail out, past memory_limit or in an autoloader an enum
   * triggers: the snapshot is let go of whatever happens, so its publisher
   * can replace and free it */
  bool bailed_out = false;
  zend_try { frankenphp_vars_to_request(return_value, table); }
  zend_catch { bailed_out = true; }
  zend_end_try();

  frankenphp_vars_release(table);
  if (bailed_out) {
    zend_bailout();
  }
}

/* {{{ thread-safe opcache reset */
PHP_FUNCTION(frankenphp_opcache_reset) {
  go_schedule_opcache_reset(frankenphp_thread_index());

  RETVAL_TRUE;
} /* }}} */

/* Try to override opcache_reset if opcache is loaded.
 * instead of resetting opcache, reboot all threads */
static void frankenphp_override_opcache_reset(void) {
  zend_function *func = zend_hash_str_find_ptr(
      CG(function_table), "opcache_reset", sizeof("opcache_reset") - 1);
  if (func != NULL && func->type == ZEND_INTERNAL_FUNCTION &&
      ((zend_internal_function *)func)->handler !=
          ZEND_FN(frankenphp_opcache_reset)) {
    ((zend_internal_function *)func)->handler =
        ZEND_FN(frankenphp_opcache_reset);
  }
}

#ifdef FRANKENPHP_TEST
/* Test-only entry point that exercises zval.h end-to-end:
 * validate -> persist (request -> persistent memory) ->
 * to_request (persistent -> fresh request memory) -> free persistent copy.
 * Compiled only when FRANKENPHP_TEST is defined; never registered
 * in production builds. */
ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(
    arginfo_frankenphp_test_persist_roundtrip, 0, 1, IS_MIXED, 0)
ZEND_ARG_TYPE_INFO(0, value, IS_MIXED, 0)
ZEND_END_ARG_INFO()

PHP_FUNCTION(frankenphp_test_persist_roundtrip) {
  zval *input;
  ZEND_PARSE_PARAMETERS_START(1, 1)
  Z_PARAM_ZVAL(input)
  ZEND_PARSE_PARAMETERS_END();

  if (!persistent_zval_validate(input)) {
    zend_throw_exception(spl_ce_LogicException,
                         "persistent_zval: value not supported (only "
                         "scalars, arrays, and enums are allowed, nested "
                         "no deeper than PERSISTENT_ZVAL_MAX_DEPTH)",
                         0);
    RETURN_THROWS();
  }

  zval persistent;
  persistent_zval_persist(&persistent, input);
  persistent_zval_to_request(return_value, &persistent);
  persistent_zval_free(&persistent);
}

static const zend_function_entry frankenphp_test_hook_functions[] = {
    PHP_FE(frankenphp_test_persist_roundtrip,
           arginfo_frankenphp_test_persist_roundtrip) PHP_FE_END};
#endif

static zend_class_entry *frankenphp_ce_request_body_too_large_exception;
static zend_class_entry *frankenphp_ce_request_body_incomplete_exception;

PHP_MINIT_FUNCTION(frankenphp) {

  frankenphp_handle_obj_handlers = std_object_handlers;
  frankenphp_handle_obj_handlers.offset = offsetof(frankenphp_handle_obj, std);
  frankenphp_handle_obj_handlers.free_obj = frankenphp_handle_obj_free;
  frankenphp_handle_obj_handlers.clone_obj = NULL;

  register_frankenphp_symbols(module_number);
  zend_class_entry *request_body_exception =
      register_class_FrankenPHP_RequestBodyException(zend_ce_exception);
  frankenphp_ce_request_body_too_large_exception =
      register_class_FrankenPHP_RequestBodyTooLargeException(
          request_body_exception);
  frankenphp_ce_request_body_incomplete_exception =
      register_class_FrankenPHP_RequestBodyIncompleteException(
          request_body_exception);

  frankenphp_background_worker_ce =
      register_class_FrankenPHP_BackgroundWorker();
  frankenphp_background_worker_ce->create_object = frankenphp_worker_handle_new;
  frankenphp_handle_implements_poll(frankenphp_background_worker_ce);
#ifndef PHP_WIN32
  /* MINIT runs once per ZTS thread — guard the atfork registration */
  static pthread_once_t atfork_once = PTHREAD_ONCE_INIT;
  pthread_once(&atfork_once, frankenphp_register_atfork);
#endif

#ifdef FRANKENPHP_TEST
  if (zend_register_functions(NULL, frankenphp_test_hook_functions, NULL,
                              MODULE_PERSISTENT) == FAILURE) {
    return FAILURE;
  }
#endif

  zend_function *func;

  // Override putenv
  func = zend_hash_str_find_ptr(CG(function_table), "putenv",
                                sizeof("putenv") - 1);
  if (func != NULL && func->type == ZEND_INTERNAL_FUNCTION) {
    ((zend_internal_function *)func)->handler = ZEND_FN(frankenphp_putenv);
  } else {
    php_error(E_WARNING, "Failed to find built-in putenv function");
  }

  // Override getenv
  func = zend_hash_str_find_ptr(CG(function_table), "getenv",
                                sizeof("getenv") - 1);
  if (func != NULL && func->type == ZEND_INTERNAL_FUNCTION) {
    ((zend_internal_function *)func)->handler = ZEND_FN(frankenphp_getenv);
  } else {
    php_error(E_WARNING, "Failed to find built-in getenv function");
  }

  // Override opcache_reset (may not be available yet if opcache loads as a
  // shared extension in PHP 8.4 and below)
  frankenphp_override_opcache_reset();

  return SUCCESS;
}

static void frankenphp_print_info_rows(const char **entries) {
  for (int i = 0; entries[i] != NULL; i += 2) {
    php_info_print_table_row(2, entries[i], entries[i + 1]);
  }
}

PHP_MINFO_FUNCTION(frankenphp) {
#ifndef PHP_WIN32
  if (UNEXPECTED(is_forked_child)) {
    return;
  }
#endif

  struct go_frankenphp_collect_phpinfo_return data =
      go_frankenphp_collect_phpinfo();
  const char **entries = (const char **)data.r0;
  const char **modules = (const char **)data.r1;
  bool bailed_out = false;

  zend_try {
    /* no Go in here: printing may bailout, and a bailout must never
     * unwind a Go frame */
    php_info_print_table_start();
    php_info_print_table_row(2, "FrankenPHP", TOSTRING(FRANKENPHP_VERSION));
    if (entries) {
      frankenphp_print_info_rows(entries);
    }
    php_info_print_table_end();

    if (modules != NULL) {
      /* the Go module list is long: collapse it in HTML */
      if (sapi_module.phpinfo_as_text) {
        php_info_print_table_start();
        php_info_print_table_header(1, "Go modules");
        php_info_print_table_end();
      } else {
        php_printf("<details><summary style=\"cursor: pointer\">Go "
                   "modules</summary>\n");
      }

      php_info_print_table_start();
      php_info_print_table_header(2, "Module", "Version");
      frankenphp_print_info_rows(modules);
      php_info_print_table_end();

      if (!sapi_module.phpinfo_as_text) {
        php_printf("</details>\n");
      }
    }
  }
  zend_catch { bailed_out = true; }
  zend_end_try();

  /* the bailout is caught: safe to hand the tables back to Go */
  go_frankenphp_release_phpinfo(data.r0, data.r1);

  if (bailed_out) {
    /* re-raise the caught bailout */
    zend_bailout();
  }
}

static zend_module_entry frankenphp_module = {
    STANDARD_MODULE_HEADER,
    "frankenphp",
    ext_functions,             /* function table */
    PHP_MINIT(frankenphp),     /* initialization */
    NULL,                      /* shutdown */
    NULL,                      /* request initialization */
    PHP_RSHUTDOWN(frankenphp), /* request shutdown */
    PHP_MINFO(frankenphp),     /* information */
    TOSTRING(FRANKENPHP_VERSION),
    STANDARD_MODULE_PROPERTIES};

static const zend_function_entry frankenphp_cli_functions[] = {
    ZEND_FE(frankenphp_log, arginfo_frankenphp_log) ZEND_FE_END};

static PHP_MINIT_FUNCTION(frankenphp_cli) {
  register_frankenphp_symbols(module_number);

#if defined(ZTS) && !defined(PHP_WIN32) && !defined(ZEND_SIGNALS)
  cli_thread = cli_self();
  cli_active = true;
#ifdef __APPLE__
  static pthread_once_t once = PTHREAD_ONCE_INIT;
  pthread_once(&once, bind_cli_pcntl);
#endif
#endif
  return SUCCESS;
}

/* same phpinfo section in CLI, without the server functions and hooks */
static zend_module_entry frankenphp_cli_module = {
    STANDARD_MODULE_HEADER,
    "frankenphp-cli",
    frankenphp_cli_functions,  /* function table */
    PHP_MINIT(frankenphp_cli), /* initialization */
    NULL,                      /* shutdown */
    NULL,                      /* request initialization */
    NULL,                      /* request shutdown */
    PHP_MINFO(frankenphp),     /* information */
    TOSTRING(FRANKENPHP_VERSION),
    STANDARD_MODULE_PROPERTIES};

static zend_string_init_interned_func_t frankenphp_default_init_interned;

/* Like OPcache: a worker never empties CG(interned_strings), so names sent by
 * clients (request variables...) must not be added to it. Other requests empty
 * it when they end and keep deduplicating */
static zend_string *ZEND_FASTCALL frankenphp_init_interned(const char *str,
                                                           size_t size,
                                                           bool permanent) {
  if (permanent || !is_worker_thread) {
    return frankenphp_default_init_interned(str, size, permanent);
  }

  return zend_string_init_existing_interned(str, size, permanent);
}

static int frankenphp_startup(sapi_module_struct *sapi_module) {
  php_import_environment_variables = get_full_env;

  int result = php_module_startup(sapi_module, &frankenphp_module);
  if (result == SUCCESS &&
      zend_string_init_interned != frankenphp_init_interned) {
    frankenphp_default_init_interned = zend_string_init_interned;
    zend_interned_strings_set_request_storage_handlers(
        zend_new_interned_string, frankenphp_init_interned,
        zend_string_init_existing_interned);
    zend_interned_strings_switch_storage(1);
  }
#ifndef PHP_WIN32
  if (result == SUCCESS) {
    for (int sig = 1; sig < NSIG; sig++) {
      struct sigaction sa;
      if (sigaction(sig, NULL, &sa) == 0 && sa.sa_handler != SIG_DFL &&
          sa.sa_handler != SIG_IGN && !(sa.sa_flags & SA_ONSTACK)) {
        sa.sa_flags |= SA_ONSTACK;
        sigaction(sig, &sa, NULL);
      }
    }
  }
#endif
#if PHP_VERSION_ID < 80500
  if (result == SUCCESS) {
    /* Override opcache here again if loaded as a shared extension
     * (php 8.4 and under) */
    frankenphp_override_opcache_reset();
  }
#endif

  return result;
}

static int frankenphp_deactivate(void) { return SUCCESS; }

#ifdef ZTS
/* ext/date's post-deactivate hook frees last_errors, which its GINIT leaves
 * uninitialized, even when a failed startup skipped its RINIT
 * TODO: remove when only PHP versions with the fix are supported (8.4.28+,
 * 8.5.13+), see https://github.com/php/php-src/pull/25127 */
static void frankenphp_init_date_globals(void) {
  zend_module_entry *date =
      zend_hash_str_find_ptr(&module_registry, ZEND_STRL("date"));
  zend_date_globals *globals = ts_resource(*date->globals_id_ptr);
  globals->last_errors = NULL;
}
#endif

static void frankenphp_handle_aborted_connection(void) {
  /* a bailout would fail php_request_startup(), let the script's first write
   * notice the abort instead */
  if (PG(during_request_startup)) {
    return;
  }

  php_handle_aborted_connection();
}

static size_t frankenphp_ub_write(const char *str, size_t str_length) {
#ifndef PHP_WIN32
  if (UNEXPECTED(is_forked_child)) {
    return 0;
  }
#endif

  struct go_ub_write_return result =
      go_ub_write(frankenphp_thread_index(), (char *)str, str_length);

  if (result.r1) {
    frankenphp_handle_aborted_connection();
  }

  return result.r0;
}

static int frankenphp_send_headers(sapi_headers_struct *sapi_headers) {
#ifndef PHP_WIN32
  if (UNEXPECTED(is_forked_child)) {
    return SAPI_HEADER_SEND_FAILED;
  }
#endif

  if (SG(request_info).no_headers == 1) {
    return SAPI_HEADER_SENT_SUCCESSFULLY;
  }

  /* Use the response code PHP already parsed; reparsing http_status_line with
   * a fixed +9 offset read out of bounds for lines shorter than 9 bytes, e.g.
   * header("HTTP/"). */
  int status = SG(sapi_headers).http_response_code;
  if (!status) {
    status = 200;
  }

  bool success = go_write_headers(frankenphp_thread_index(), status,
                                  &sapi_headers->headers);
  if (success) {
    return SAPI_HEADER_SENT_SUCCESSFULLY;
  }

  return SAPI_HEADER_SEND_FAILED;
}

static void frankenphp_sapi_flush(void *server_context) {
#ifndef PHP_WIN32
  if (UNEXPECTED(is_forked_child)) {
    return;
  }
#endif

  sapi_send_headers();
  if (go_sapi_flush(frankenphp_thread_index())) {
    frankenphp_handle_aborted_connection();
  }
}

static size_t frankenphp_read_post(char *buffer, size_t count_bytes) {
  struct go_read_post_return result =
      go_read_post(frankenphp_thread_index(), buffer, count_bytes);

  if (result.r1 == FRANKENPHP_READ_POST_OK) {
    return result.r0;
  }

  /* PHP never asks again after a short read and serves php://input from its
   * buffer: drop it so a read retried after the exception doesn't get a
   * prefix of the body */
  if (SG(request_info).request_body != NULL) {
    php_stream_truncate_set_size(SG(request_info).request_body, 0);
  }

  /* php://input can't report read errors, throw so user code doesn't take
   * the truncated body for a complete one. Worker request startup and
   * shutdown run in frankenphp_handle_request()'s frame, not in user code. */
  zend_execute_data *ex = EG(current_execute_data);
  if (ex != NULL &&
      !(ex->func != NULL && ex->func->type == ZEND_INTERNAL_FUNCTION &&
        ex->func->internal_function.handler ==
            ZEND_FN(frankenphp_handle_request))) {
    if (result.r1 == FRANKENPHP_READ_POST_TOO_LARGE) {
      zend_throw_exception(frankenphp_ce_request_body_too_large_exception,
                           "Request body too large", 0);
    } else {
      zend_throw_exception(frankenphp_ce_request_body_incomplete_exception,
                           "Request body incomplete", 0);
    }
  }

  return 0;
}

static char *frankenphp_read_cookies(void) {
  return go_read_cookies(frankenphp_thread_index());
}

/* all variables with well defined keys can safely be registered like this */
static inline void frankenphp_register_trusted_var(zend_string *z_key,
                                                   char *value, size_t val_len,
                                                   HashTable *ht) {
  if (value == NULL) {
    zval empty;
    ZVAL_EMPTY_STRING(&empty);
    zend_hash_update(ht, z_key, &empty);
    return;
  }
  size_t new_val_len = val_len;

  if (!should_filter_var ||
      sapi_module.input_filter(PARSE_SERVER, ZSTR_VAL(z_key), &value,
                               new_val_len, &new_val_len)) {
    zval z_value;
    ZVAL_STRINGL_FAST(&z_value, value, new_val_len);
    zend_hash_update(ht, z_key, &z_value);
  }
}

/* Register known $_SERVER variables in bulk to avoid cgo overhead */
void frankenphp_register_server_vars(zval *track_vars_array,
                                     frankenphp_server_vars vars) {
  HashTable *ht = Z_ARRVAL_P(track_vars_array);
  /* Account for REQUEST_TIME / REQUEST_TIME_FLOAT, optional PHP_AUTH_* entries
   * added by PHP after register_server_variables(), and prepared/worker env
   * without double-counting scoped worker keys shared with prepared_env. */
  size_t total_vars = vars.total_num_vars + 2;
  if (UNEXPECTED(SG(request_info).auth_user != NULL)) {
    total_vars++;
  }
  if (UNEXPECTED(SG(request_info).auth_password != NULL)) {
    total_vars++;
  }
  if (UNEXPECTED(SG(request_info).auth_digest != NULL)) {
    total_vars++;
  }
  /* worker_env is only copied whole along with prepared_env */
  if (prepared_env != NULL) {
    size_t extra_env = zend_hash_num_elements(prepared_env);
    if (worker_env != NULL && zend_hash_num_elements(worker_env) > extra_env) {
      extra_env = zend_hash_num_elements(worker_env);
    }
    total_vars += extra_env;
  } else if (worker_env != NULL) {
    /* FRANKENPHP_WORKER and FRANKENPHP_WORKER_NAME */
    total_vars += 2;
  }
  uint32_t base_size = main_thread_server_base->nTableSize;
  if (EXPECTED(zend_hash_num_elements(ht) == 0 && total_vars <= base_size &&
               total_vars > (base_size >> 1))) {
    /* main_thread_server_base is IS_ARRAY_IMMUTABLE and matches this request's
     * HashTable size class, so zend_array_dup() copies the OS env + static CGI
     * entries in one memcpy without overallocating or rehashing. */
    HashTable *dup = zend_array_dup(main_thread_server_base);
    zend_array_release(ht);
    ZVAL_ARR(track_vars_array, dup);
    ht = dup;
  } else {
    zend_hash_extend(ht, total_vars, 0);
    zend_hash_copy(ht, main_thread_server_base, NULL);
  }

  // update values with variable strings
#define FRANKENPHP_REGISTER_VAR(name)                                          \
  frankenphp_register_trusted_var(frankenphp_strings.name, vars.name,          \
                                  vars.name##_len, ht)

  FRANKENPHP_REGISTER_VAR(remote_addr);
  FRANKENPHP_REGISTER_VAR(remote_host);
  FRANKENPHP_REGISTER_VAR(remote_port);
  FRANKENPHP_REGISTER_VAR(document_root);
  FRANKENPHP_REGISTER_VAR(path_info);
  if (vars.path_translated_len != 0) {
    FRANKENPHP_REGISTER_VAR(path_translated);
  }
  FRANKENPHP_REGISTER_VAR(php_self);
  FRANKENPHP_REGISTER_VAR(document_uri);
  FRANKENPHP_REGISTER_VAR(script_filename);
  FRANKENPHP_REGISTER_VAR(script_name);
  FRANKENPHP_REGISTER_VAR(ssl_cipher);
  FRANKENPHP_REGISTER_VAR(server_name);
  FRANKENPHP_REGISTER_VAR(server_port);
  if (vars.server_addr_len != 0) {
    FRANKENPHP_REGISTER_VAR(server_addr);
  }
  FRANKENPHP_REGISTER_VAR(content_length);
  FRANKENPHP_REGISTER_VAR(server_protocol);
  FRANKENPHP_REGISTER_VAR(http_host);
  FRANKENPHP_REGISTER_VAR(request_uri);

#undef FRANKENPHP_REGISTER_VAR

  /* update values with hard-coded zend_strings (constant CGI entries are
   * already populated from main_thread_server_base) */
  zval zv;
  ZVAL_STR(&zv, vars.request_scheme);
  zend_hash_update(ht, frankenphp_strings.request_scheme, &zv);
  ZVAL_STR(&zv, vars.ssl_protocol);
  zend_hash_update(ht, frankenphp_strings.ssl_protocol, &zv);
  ZVAL_STR(&zv, vars.https);
  zend_hash_update(ht, frankenphp_strings.https, &zv);
}

/** Create an immutable zend_string that lasts for the whole process **/
zend_string *frankenphp_init_persistent_string(const char *string, size_t len) {
  /* persistent strings will be ignored by the GC at the end of a request */
  zend_string *z_string = zend_string_init(string, len, 1);
  zend_string_hash_val(z_string);

  /* interned strings will not be ref counted by the GC */
  GC_ADD_FLAGS(z_string, IS_STR_INTERNED);

  return z_string;
}

/* initialize all hard-coded zend_strings once per process */
static void frankenphp_init_interned_strings(void) {
  if (frankenphp_strings.remote_addr != NULL) {
    return; /* already initialized */
  }

#define F_INITIALIZE_FIELD(name, str)                                          \
  frankenphp_strings.name =                                                    \
      frankenphp_init_persistent_string(str, sizeof(str) - 1);

  FRANKENPHP_INTERNED_STRINGS_LIST(F_INITIALIZE_FIELD)
#undef F_INITIALIZE_FIELD
}

/* Register variables from SG(request_info) into $_SERVER */
static inline void
frankenphp_register_variable_from_request_info(zend_string *zKey, char *value,
                                               bool must_be_present,
                                               zval *track_vars_array) {
  if (value != NULL) {
    frankenphp_register_trusted_var(zKey, value, strlen(value),
                                    Z_ARRVAL_P(track_vars_array));
  } else if (must_be_present) {
    frankenphp_register_trusted_var(zKey, NULL, 0,
                                    Z_ARRVAL_P(track_vars_array));
  }
}

static void
frankenphp_register_variables_from_request_info(zval *track_vars_array) {
  frankenphp_register_variable_from_request_info(
      frankenphp_strings.content_type, (char *)SG(request_info).content_type,
      true, track_vars_array);
  frankenphp_register_variable_from_request_info(
      frankenphp_strings.query_string, SG(request_info).query_string, true,
      track_vars_array);
  frankenphp_register_variable_from_request_info(frankenphp_strings.remote_user,
                                                 SG(request_info).auth_user,
                                                 false, track_vars_array);
  frankenphp_register_variable_from_request_info(
      frankenphp_strings.request_method,
      (char *)SG(request_info).request_method, false, track_vars_array);
}

/* Only hard-coded keys may be registered this way */
void frankenphp_register_known_variable(zend_string *z_key, char *value,
                                        size_t val_len,
                                        zval *track_vars_array) {
  frankenphp_register_trusted_var(z_key, value, val_len,
                                  Z_ARRVAL_P(track_vars_array));
}

/* variables with user-defined keys must be registered safely
 * see: php_variables.c -> php_register_variable_ex (#1106) */
void frankenphp_register_variable_safe(char *key, char *val, size_t val_len,
                                       zval *track_vars_array) {
  if (key == NULL) {
    return;
  }
  if (val == NULL) {
    val = "";
  }
  size_t new_val_len = val_len;
  if (!should_filter_var ||
      sapi_module.input_filter(PARSE_SERVER, key, &val, new_val_len,
                               &new_val_len)) {
    php_register_variable_safe(key, val, new_val_len, track_vars_array);
  }
}

static void frankenphp_register_variables(zval *track_vars_array) {
  /* https://www.php.net/manual/en/reserved.variables.server.php */

  /* In CGI mode, the environment is part of the $_SERVER variables.
   * $_SERVER and $_ENV should only contain values from the original
   * environment, not values added though putenv
   */
  /* import environment and CGI variables from the request context in go */
  bool has_prepared_env =
      go_register_server_variables(frankenphp_thread_index(), track_vars_array);

  /* Some variables are already present in SG(request_info) */
  frankenphp_register_variables_from_request_info(track_vars_array);

  /* The prepared environment is registered last and can overwrite any value */
  if (has_prepared_env) {
    frankenphp_copy_prepared_env(Z_ARRVAL_P(track_vars_array));
  } else {
    frankenphp_copy_worker_identity(Z_ARRVAL_P(track_vars_array));
  }
}

static void frankenphp_log_message(const char *message, int syslog_type_int) {
#ifdef PHP_WIN32
  /* win32/syslog.h doesn't use the standard syslog priority values */
  switch (syslog_type_int) {
  case LOG_CRIT:
    syslog_type_int = 2;
    break;
  case LOG_ERR:
    syslog_type_int = 3;
    break;
  case LOG_WARNING:
    syslog_type_int = 4;
    break;
  case LOG_NOTICE:
    syslog_type_int = 5;
    break;
  }
#endif
  go_log(frankenphp_thread_index(), (char *)message, syslog_type_int);
}

static char *frankenphp_getenv(const char *name, size_t name_len) {
  zval *env_val = frankenphp_lookup_env(name, name_len);
  if (env_val && Z_TYPE_P(env_val) == IS_STRING) {
    zend_string *str = Z_STR_P(env_val);
    return ZSTR_VAL(str);
  }

  return NULL;
}

/* php.ini files and php_ini directives override these defaults. */
static void frankenphp_ini_defaults(HashTable *configuration_hash) {
  if (go_is_hot_reload_enabled()) {
    /* Otherwise, a page reloaded right after a change may run the old code. */
    zval tmp;
    ZVAL_NEW_STR(&tmp, zend_string_init("0", sizeof("0") - 1, 1));
    zend_hash_str_update(configuration_hash, "opcache.revalidate_freq",
                         sizeof("opcache.revalidate_freq") - 1, &tmp);
  }
}

sapi_module_struct frankenphp_sapi_module = {
    "frankenphp", /* name */
    "FrankenPHP", /* pretty name */

    frankenphp_startup,          /* startup */
    php_module_shutdown_wrapper, /* shutdown */

    NULL,                  /* activate */
    frankenphp_deactivate, /* deactivate */

    frankenphp_ub_write,   /* unbuffered write */
    frankenphp_sapi_flush, /* flush */
    NULL,                  /* get uid */
    frankenphp_getenv,     /* getenv */

    php_error, /* error handler */

    NULL,                    /* header handler */
    frankenphp_send_headers, /* send headers handler */
    NULL,                    /* send header handler */

    frankenphp_read_post,    /* read POST data */
    frankenphp_read_cookies, /* read Cookies */

    frankenphp_register_variables, /* register server variables */
    frankenphp_log_message,        /* Log message */
    NULL,                          /* Get request time */
#if PHP_VERSION_ID < 80700
    NULL, /* Child terminate */
#endif

    STANDARD_SAPI_MODULE_PROPERTIES};

/* Sets thread name for profiling and debugging.
 *
 * Adapted from https://github.com/Pithikos/C-Thread-Pool
 * Copyright: Johan Hanssen Seferidis
 * License: MIT
 */
static void set_thread_name(char *thread_name) {
#ifdef __linux__
  /* Use prctl instead to prevent using _GNU_SOURCE flag and implicit
   * declaration */
  prctl(PR_SET_NAME, thread_name);
#elif defined(__APPLE__) && defined(__MACH__)
  pthread_setname_np(thread_name);
#elif defined(__FreeBSD__) || defined(__OpenBSD__)
  pthread_set_name_np(pthread_self(), thread_name);
#endif
}

/* Like php-fpm, answer a script that can't be opened instead of compiling it */
static bool open_primary_script(zend_file_handle *file_handle) {
  bool orig_display_errors = PG(display_errors);
  PG(display_errors) = 0;
  zend_result result = zend_stream_open(file_handle);
  PG(display_errors) = orig_display_errors;
  if (EXPECTED(result == SUCCESS)) {
    return true;
  }

  int open_errno = errno;
  zend_try {
    if (open_errno == EACCES) {
      SG(sapi_headers).http_response_code = 403;
      PUTS("Access denied.\n");
    } else {
      SG(sapi_headers).http_response_code = 404;
      PUTS("No input file specified.\n");
    }
  }
  zend_catch {}
  zend_end_try();

  /* a worker whose script disappeared must count as failing */
  EG(exit_status) = 255;
  return false;
}

static inline void reset_sandboxed_environment() {
  if (sandboxed_env != NULL) {
    zend_hash_release(sandboxed_env);
    sandboxed_env = NULL;
  }
  if (prepared_env != NULL) {
    zend_hash_release(prepared_env);
    prepared_env = NULL;
  }
  if (worker_env != NULL) {
    zend_hash_release(worker_env);
    worker_env = NULL;
  }
}

/* Adds a key/value pair to the per-thread prepared environment, exposing
 *  env vars from the php(_server) directive to getenv() and $_ENV. */
void frankenphp_add_to_prepared_env(char *name, size_t name_len, char *val,
                                    size_t val_len, size_t size) {
  if (prepared_env == NULL) {
    prepared_env = zend_new_array(size);
  }
  zval zv = {0};
  ZVAL_STRINGL(&zv, val, val_len);
  zend_hash_str_update(prepared_env, name, name_len, &zv);
}

#if defined(ZTS) && PHP_VERSION_ID < 80700
/* Destroys the persistent resources of the thread (pfsockopen(), persistent
 * PDO connections...) while the thread and its modules are still intact.
 * Since PHP 8.4 (php-src 5941cdaa), ts_free_thread() no longer does it:
 * zend_shutdown() destroys the lists of the threads still registered in TSRM,
 * which a thread that exits earlier is not, so every thread restart (reboot,
 * max_requests) leaked them. Up to PHP 8.3, ts_free_thread() destroys the
 * list itself, but a reboot with a persistent stream then aborts with a
 * corrupted heap. PHP 8.7 destroys the list in ts_free_thread() again
 * (php-src 0a98b979), the same way as here. */
static void frankenphp_destroy_thread_persistent_list(void) {
  dtor_func_t destructor = EG(persistent_list).pDestructor;
  volatile bool completed = false;

  do {
    zend_try {
      zend_hash_graceful_reverse_destroy(&EG(persistent_list));
      completed = true;
    }
    zend_end_try();
  } while (!completed);

  /* An empty list again, so that destroying it a second time is harmless */
  zend_hash_init(&EG(persistent_list), 8, NULL, destructor, 1);
}
#endif

static void *php_thread(void *arg) {
  thread_index = (uintptr_t)arg;
  char thread_name[16] = {0};
  snprintf(thread_name, 16, "php-%" PRIxPTR, thread_index);
  set_thread_name(thread_name);

#ifdef FRANKENPHP_HAS_KILL_SIGNAL
  /* The spawning Go-managed M may block realtime signals, which the
   * new pthread inherits. Unblock FRANKENPHP_KILL_SIGNAL here so
   * force-kill deliveries are not silently dropped. */
  sigset_t unblock;
  sigemptyset(&unblock);
  sigaddset(&unblock, FRANKENPHP_KILL_SIGNAL);
  pthread_sigmask(SIG_UNBLOCK, &unblock, NULL);
#endif

  /* Initial allocation of all global PHP memory for this thread */
#ifdef ZTS
  (void)ts_resource(0);
#ifdef PHP_WIN32
  ZEND_TSRMLS_CACHE_UPDATE();
#endif
  zend_update_current_locale();
  frankenphp_init_date_globals();
#endif

  /* Publish this thread's force-kill slot to Go so the graceful-drain
   * grace period can wake it from a busy PHP loop or blocking syscall. */
  frankenphp_register_thread_for_kill(thread_index);

#if !defined(PHP_WIN32) && defined(SIGURG)
  /* Must follow this thread's first call into Go, which unblocks SIGURG:
   * a preemption signal landing in PHP makes system calls fail with EINTR */
  sigset_t preemption;
  sigemptyset(&preemption);
  sigaddset(&preemption, SIGURG);
  pthread_sigmask(SIG_BLOCK, &preemption, NULL);
#endif

  bool thread_is_healthy = true;
  bool has_attempted_shutdown = false;

  /* Main loop of the PHP thread, execute a PHP script and repeat until Go
   * signals to stop */
  zend_first_try {
    char *scriptName = NULL;
    while ((scriptName = go_frankenphp_before_script_execution(thread_index))) {
      has_attempted_shutdown = false;

      bool request_has_no_body = frankenphp_update_request_context();

      if (UNEXPECTED(php_request_startup() == FAILURE)) {
        /* only the request failed, the thread can serve the next one */
        has_attempted_shutdown = true;
        if (!SG(headers_sent)) {
          SG(sapi_headers).http_response_code = 500;
        }
        reset_sandboxed_environment();
        php_request_shutdown((void *)0);
        sandboxed_env = NULL;
        frankenphp_forget_kept_request_bodies();
        frankenphp_free_request_context();
        go_frankenphp_after_script_execution(thread_index, EG(exit_status));
        continue;
      }

      /* Optimization: skip sapi_deactivate()'s post-body drain CGO round-trip
       * on bodyless requests */
      if (request_has_no_body) {
        SG(post_read) = true;
      }

#if PHP_VERSION_ID < 80500
      /* Override opcache here again if loaded as a shared extension
       * (php 8.4 and under) */
      frankenphp_override_opcache_reset();
#endif

      zend_file_handle file_handle;
      zend_stream_init_filename(&file_handle, scriptName);

      file_handle.primary_script = 1;
      EG(exit_status) = 0;

      /* Execute the PHP script, potential bailout to zend_catch. A body over
       * the limit was rejected while parsing the request. */
      if (EXPECTED(!go_is_context_done(thread_index)) &&
          EXPECTED(open_primary_script(&file_handle))) {
        php_execute_script(&file_handle);
      }
#ifndef PHP_WIN32
      if (UNEXPECTED(is_forked_child)) {
        _exit(EG(exit_status));
      }
#endif
      zend_destroy_file_handle(&file_handle);
      reset_sandboxed_environment();

      /* Update the last memory usage for metrics */
      __atomic_store_n(&thread_metrics[thread_index].last_memory_usage,
                       zend_memory_usage(0), __ATOMIC_RELAXED);

      has_attempted_shutdown = true;

#ifdef HAVE_PHP_SESSION
      /* A bailout inside a user save handler skips the cleanup that clears
       * PS(in_save_handler); RSHUTDOWN's recursion guard then refuses to run
       * the handler's close() and any resource it holds leaks
       * (https://github.com/php/frankenphp/issues/2368). See
       * https://github.com/php/php-src/blob/900797e54fb8d21a761205e5788b9275dc1c7c0e/ext/session/mod_user.c#L29
       * fpm doesn't run into this because it kills timed out processes, which
       * releases all resources:
       * https://github.com/php/php-src/blob/900797e54fb8d21a761205e5788b9275dc1c7c0e/sapi/fpm/fpm/fpm_request.c#L276
       */
      PS(in_save_handler) = false;
#endif

      /* shutdown the request, potential bailout to zend_catch */
      php_request_shutdown((void *)0);
      /* a putenv() from a shutdown function or destructor created a new
       * sandbox on the request heap, which php_request_shutdown() just freed */
      sandboxed_env = NULL;
      frankenphp_forget_kept_request_bodies();
      frankenphp_free_request_context();
      go_frankenphp_after_script_execution(thread_index, EG(exit_status));
    }
  }
  zend_catch {
#ifndef PHP_WIN32
    if (UNEXPECTED(is_forked_child)) {
      _exit(EG(exit_status));
    }
#endif

    /* Critical failure from php_execute_script or php_request_shutdown, mark
     * the thread as unhealthy */
    thread_is_healthy = false;
    if (!has_attempted_shutdown) {
      /* php_request_shutdown() was not called, force a shutdown now */
      reset_sandboxed_environment();
      zend_try { php_request_shutdown((void *)0); }
      zend_catch {}
      zend_end_try();
      sandboxed_env = NULL;
    }
    frankenphp_forget_kept_request_bodies();

    /* Log the last error message, it must be cleared to prevent a crash when
     * freeing execution globals */
    if (PG(last_error_message)) {
      go_log_attrs(thread_index, PG(last_error_message), 8, NULL);
      PG(last_error_message) = NULL;
      PG(last_error_file) = NULL;
    }
    frankenphp_free_request_context();
    go_frankenphp_after_script_execution(thread_index, EG(exit_status));
  }
  zend_end_try();

  /* frankenphp_update_local_thread_context() only releases the stop socket on
   * recycle: close it here too, so it does not outlive the thread on shutdown,
   * reboot or an unhealthy exit. */
  if (is_background_worker) {
    frankenphp_reset_background_worker();
  }

  /* Must precede ts_free_thread: that frees the TSRM storage backing
   * the slot's &EG() pointers. Clearing first means any concurrent
   * force-kill either ran before us or sees a zero slot. */
  go_frankenphp_clear_force_kill_slot(thread_index);

#ifdef ZEND_MAX_EXECUTION_TIMERS
  /* PHP creates the timer of a thread as it starts but only deletes it at the
   * end of a request: one that never ran a script would leave it behind */
  if (EG(pid) == getpid()) {
    timer_delete(EG(max_execution_timer_timer));
    EG(pid) = 0;
  }
#endif

  /* free all global PHP memory reserved for this thread */
#ifdef ZTS
#if PHP_VERSION_ID < 80700
  frankenphp_destroy_thread_persistent_list();
#endif
  ts_free_thread();
#endif

  /* Thread is healthy, signal to Go that the thread has shut down */
  if (thread_is_healthy) {
    go_frankenphp_on_thread_shutdown(thread_index);
    return NULL;
  }

  go_log(thread_index, "Restarting unhealthy thread", LOG_WARNING);

  if (!frankenphp_new_php_thread(thread_index)) {
    /* probably unreachable */
    go_log(thread_index, "Failed to restart an unhealthy thread", LOG_ERR);
  }

  return NULL;
}

static void *php_main(void *arg) {
#ifndef ZEND_WIN32
  /*
   * SIGPIPE must be masked in non-Go threads:
   * https://pkg.go.dev/os/signal#hdr-Go_programs_that_use_cgo_or_SWIG
   */
  sigset_t set;
  sigemptyset(&set);
  sigaddset(&set, SIGPIPE);

  if (pthread_sigmask(SIG_BLOCK, &set, NULL) != 0) {
    perror("failed to block SIGPIPE");
    exit(EXIT_FAILURE);
  }
#endif

  set_thread_name("php-main");

#ifdef ZTS
#if (PHP_VERSION_ID >= 80300)
  php_tsrm_startup_ex((intptr_t)arg);
#else
  php_tsrm_startup();
#endif
/*tsrm_error_set(TSRM_ERROR_LEVEL_INFO, NULL);*/
#ifdef PHP_WIN32
  ZEND_TSRMLS_CACHE_UPDATE();
#endif
#endif

  sapi_startup(&frankenphp_sapi_module);

  /* TODO: adapted from https://github.com/php/php-src/pull/16958, remove when
   * merged. */
#ifdef PHP_WIN32
  {
    const DWORD flags = GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
                        GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT;
    HMODULE module;
    /* Use a larger buffer to support long module paths on Windows. */
    wchar_t filename[32768];
    if (GetModuleHandleExW(flags, (LPCWSTR)&frankenphp_sapi_module, &module)) {
      const DWORD filename_capacity = (DWORD)_countof(filename);
      DWORD len = GetModuleFileNameW(module, filename, filename_capacity);
      if (len > 0 && len < filename_capacity) {
        wchar_t *slash = wcsrchr(filename, L'\\');
        if (slash) {
          *slash = L'\0';
          if (!SetDllDirectoryW(filename)) {
            fprintf(stderr, "Warning: SetDllDirectoryW failed (error %lu)\n",
                    GetLastError());
          }
        }
      }
    }
  }
#endif

#ifdef ZEND_MAX_EXECUTION_TIMERS
  /* overwrite php.ini with custom user settings */
  char *php_ini_overrides = go_get_custom_php_ini(false);
#else
  /* overwrite php.ini with custom user settings and disable
   * max_execution_timers */
  char *php_ini_overrides = go_get_custom_php_ini(true);
#endif

  if (php_ini_overrides != NULL) {
    frankenphp_sapi_module.ini_entries = php_ini_overrides;
  }

  frankenphp_sapi_module.ini_defaults = frankenphp_ini_defaults;

  frankenphp_init_interned_strings();

  /* take a snapshot of the environment for sandboxing */
  if (main_thread_env == NULL) {
    main_thread_env = pemalloc(sizeof(HashTable), 1);
    zend_hash_init(main_thread_env, 8, NULL, NULL, 1);
    go_init_os_env(main_thread_env);
    GC_SET_REFCOUNT(main_thread_env, 2);
    GC_ADD_FLAGS(main_thread_env, IS_ARRAY_IMMUTABLE);

    /* Pre-build an immutable $_SERVER base containing main_thread_env plus the
     * constant CGI entries, sized for 29 CGI vars (cgi.go), 2 REQUEST_TIME*
     * entries, and ~9 typical HTTP headers (zend_hash_init rounds up to the
     * next power of 2) so zend_array_dup() initializes $_SERVER in a single
     * memcpy without rehashing or overallocating. */
    const uint32_t expected_cgi_and_header_vars = 29 + 2 + 9;
    uint32_t base_cap =
        zend_hash_num_elements(main_thread_env) + expected_cgi_and_header_vars;
    main_thread_server_base = pemalloc(sizeof(HashTable), 1);
    zend_hash_init(main_thread_server_base, base_cap, NULL, NULL, 1);
    zend_hash_extend(main_thread_server_base, base_cap, 0);
    zend_hash_copy(main_thread_server_base, main_thread_env, NULL);

    zval zv;
    ZVAL_STR(&zv, frankenphp_strings.cgi11);
    zend_hash_update(main_thread_server_base,
                     frankenphp_strings.gateway_interface, &zv);
    ZVAL_STR(&zv, frankenphp_strings.frankenphp);
    zend_hash_update(main_thread_server_base,
                     frankenphp_strings.server_software, &zv);
    ZVAL_STR(&zv, frankenphp_strings.empty);
    zend_hash_update(main_thread_server_base, frankenphp_strings.auth_type,
                     &zv);
    zend_hash_update(main_thread_server_base, frankenphp_strings.remote_ident,
                     &zv);

    GC_SET_REFCOUNT(main_thread_server_base, 2);
    GC_ADD_FLAGS(main_thread_server_base, IS_ARRAY_IMMUTABLE);
  }

  frankenphp_sapi_module.startup(&frankenphp_sapi_module);

#if FRANKENPHP_OPCACHE_RESTART_HOOK
  /* Report the opcache restarts that opcache schedules on its own */
  zend_accel_schedule_restart_hook = frankenphp_opcache_restart_hook;
#endif

  /* check if a default filter is set in php.ini and only filter if
   * it is, this is deprecated and will be removed in PHP 9 */
  char *default_filter;
  cfg_get_string("filter.default", &default_filter);
  should_filter_var = default_filter != NULL;
  original_user_abort_setting = PG(ignore_user_abort);

  go_frankenphp_main_thread_is_ready();

  /* channel closed, shutdown gracefully. drainPHPThreads has already
   * waited for every PHP thread to exit (state.Done), so SAPI/TSRM
   * teardown here is safe. */
  frankenphp_sapi_module.shutdown(&frankenphp_sapi_module);

  sapi_shutdown();
#ifdef ZTS
  tsrm_shutdown();
#endif

  if (frankenphp_sapi_module.ini_entries) {
    free((char *)frankenphp_sapi_module.ini_entries);
    frankenphp_sapi_module.ini_entries = NULL;
  }

  go_frankenphp_shutdown_main_thread();

  return NULL;
}

int frankenphp_new_main_thread(int num_threads) {
  pthread_t thread;

  if (pthread_create(&thread, NULL, &php_main, (void *)(intptr_t)num_threads) !=
      0) {
    return -1;
  }

  return pthread_detach(thread);
}

bool frankenphp_new_php_thread(uintptr_t thread_index) {
  pthread_t thread;
  if (pthread_create(&thread, NULL, &php_thread, (void *)thread_index) != 0) {
    return false;
  }
  pthread_detach(thread);
  return true;
}

/* }}} */

static void *execute_script_cli(void *arg) {
  cli_exec_args_t *args = (cli_exec_args_t *)arg;

#ifndef PHP_WIN32
  sigset_t cli_signals;
  frankenphp_fill_cli_signal_set(&cli_signals);
  pthread_sigmask(SIG_UNBLOCK, &cli_signals, NULL);
#endif

/* On Windows the prebuilt php8embed.lib CLI objects are compiled with /GL
 * (LTCG), unusable by lld-link; the workflow strips them, so the emulated CLI
 * below is the only implementation available there. */
#if PHP_VERSION_ID >= 80600 && !defined(PHP_WIN32)
  return (void *)(intptr_t)do_php_cli(args->argc, args->argv);
#else
  return (void *)(intptr_t)emulate_script_cli(args);
#endif
}

static int (*previous_php_register_internal_extensions_func)(void) = NULL;

/* the CLI SAPIs take no extra modules: hook their module startup */
static int register_frankenphp_module(void) {
  if (previous_php_register_internal_extensions_func() != SUCCESS) {
    return FAILURE;
  }

#ifndef PHP_WIN32
  /* mark only: a CLI child must survive its PHP thread's exit */
  static pthread_once_t cli_atfork_once = PTHREAD_ONCE_INIT;
  pthread_once(&cli_atfork_once, frankenphp_register_cli_atfork);
#endif

  return zend_register_internal_module(&frankenphp_cli_module) == NULL
             ? FAILURE
             : SUCCESS;
}

int frankenphp_execute_script_cli(char *script, int argc, char **argv,
                                  bool eval) {
  pthread_t thread;
  int err;
  void *exit_status;

  cli_exec_args_t args = {
      .script = script, .argc = argc, .argv = argv, .eval = eval};

  /* a failed join leaves the hook installed: don't save it as its own
   * predecessor */
  if (php_register_internal_extensions_func != register_frankenphp_module) {
    previous_php_register_internal_extensions_func =
        php_register_internal_extensions_func;
  }
  php_register_internal_extensions_func = register_frankenphp_module;

  /*
   * Start the script in a dedicated thread to prevent conflicts between Go and
   * PHP signal handlers
   */
  err = pthread_create(&thread, NULL, execute_script_cli, &args);
  if (err != 0) {
    php_register_internal_extensions_func =
        previous_php_register_internal_extensions_func;
    return err;
  }

  err = pthread_join(thread, &exit_status);
  if (err != 0) {
    /* the CLI thread may still be inside the hook */
    return err;
  }

  php_register_internal_extensions_func =
      previous_php_register_internal_extensions_func;
  return (intptr_t)exit_status;
}

int frankenphp_get_current_memory_limit() { return PG(memory_limit); }

void frankenphp_init_thread_metrics(int max_threads) {
  thread_metrics = calloc(max_threads, sizeof(frankenphp_thread_metrics));
}

void frankenphp_destroy_thread_metrics(void) {
  free(thread_metrics);
  thread_metrics = NULL;
}

size_t frankenphp_get_thread_memory_usage(uintptr_t thread_index) {
  return __atomic_load_n(&thread_metrics[thread_index].last_memory_usage,
                         __ATOMIC_RELAXED);
}

static zend_module_entry **modules = NULL;
static int modules_len = 0;
static int (*original_php_register_internal_extensions_func)(void) = NULL;

int register_internal_extensions(void) {
  if (original_php_register_internal_extensions_func != NULL &&
      original_php_register_internal_extensions_func() != SUCCESS) {
    return FAILURE;
  }

  /* modules is kept for the process lifetime: every php_module_startup()
   * (main thread reboots, a new Init()) registers the modules again */
  for (int i = 0; i < modules_len; i++) {
    if (zend_register_internal_module(modules[i]) == NULL) {
      return FAILURE;
    }
  }

  return SUCCESS;
}

void register_extensions(zend_module_entry **m, int len) {
  /* install the hook only once, or it would become its own predecessor */
  if (modules != NULL || len <= 0) {
    return;
  }

  modules = pemalloc(len * sizeof(*modules), 1);
  memcpy(modules, m, len * sizeof(*modules));
  modules_len = len;

  original_php_register_internal_extensions_func =
      php_register_internal_extensions_func;
  php_register_internal_extensions_func = register_internal_extensions;
}
