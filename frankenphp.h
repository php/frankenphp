#ifndef _FRANKENPHP_H
#define _FRANKENPHP_H

#ifdef _WIN32
// Define this to prevent windows.h from including legacy winsock.h
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif

#include <intsafe.h>
#include <windows.h>
#include <winerror.h>
#include <winsock2.h>
#include <ws2tcpip.h>
#endif

#include <Zend/zend_modules.h>
#include <Zend/zend_types.h>
#include <php_version.h>
#include <stdbool.h>
#include <stdint.h>

#ifndef PHP_WIN32
#include <pthread.h>
#include <signal.h>
#endif

/* Platform capabilities for the force-kill primitive; declared in the
 * header so Go (via CGo) gets the correct struct layout too. */
#if !defined(PHP_WIN32) && defined(SIGRTMIN)
#define FRANKENPHP_HAS_KILL_SIGNAL 1
#define FRANKENPHP_KILL_SIGNAL (SIGRTMIN + 3)
#endif

#if PHP_VERSION_ID >= 80700
typedef atomic_bool frankenphp_atomic_bool;
#define frankenphp_atomic_bool_load(obj) atomic_load(obj)
#define frankenphp_atomic_bool_store(obj, desired) atomic_store(obj, desired)
#else
#include <Zend/zend_atomic.h>
typedef zend_atomic_bool frankenphp_atomic_bool;
#define frankenphp_atomic_bool_load(obj) zend_atomic_bool_load(obj)
#define frankenphp_atomic_bool_store(obj, desired)                             \
  zend_atomic_bool_store(obj, desired)
#endif

typedef struct {
  frankenphp_atomic_bool *vm_interrupt;
  frankenphp_atomic_bool *timed_out;
#ifdef FRANKENPHP_HAS_KILL_SIGNAL
  pthread_t tid;
#elif defined(PHP_WIN32)
  HANDLE thread_handle;
#endif
} force_kill_slot;

#if defined(ZTS) && PHP_VERSION_ID >= 80400
#define FRANKENPHP_OPCACHE_RESTART_HOOK 1
#else
#define FRANKENPHP_OPCACHE_RESTART_HOOK 0
#endif

#ifndef FRANKENPHP_VERSION
#define FRANKENPHP_VERSION dev
#endif
#define STRINGIFY(x) #x
#define TOSTRING(x) STRINGIFY(x)

typedef struct go_string {
  size_t len;
  char *data;
} go_string;

typedef struct frankenphp_server_vars {
  size_t total_num_vars;
  char *remote_addr;
  size_t remote_addr_len;
  char *remote_host;
  size_t remote_host_len;
  char *remote_port;
  size_t remote_port_len;
  char *document_root;
  size_t document_root_len;
  char *path_info;
  size_t path_info_len;
  char *path_translated;
  size_t path_translated_len;
  char *php_self;
  size_t php_self_len;
  char *document_uri;
  size_t document_uri_len;
  char *script_filename;
  size_t script_filename_len;
  char *script_name;
  size_t script_name_len;
  char *server_name;
  size_t server_name_len;
  char *server_port;
  size_t server_port_len;
  char *server_addr;
  size_t server_addr_len;
  char *content_length;
  size_t content_length_len;
  char *server_protocol;
  size_t server_protocol_len;
  char *http_host;
  size_t http_host_len;
  char *request_uri;
  size_t request_uri_len;
  char *ssl_cipher;
  size_t ssl_cipher_len;
  zend_string *request_scheme;
  zend_string *ssl_protocol;
  zend_string *https;
} frankenphp_server_vars;

/**
 * Cached interned strings for memory and performance benefits
 * Add more hard-coded strings here if needed
 */
#define FRANKENPHP_INTERNED_STRINGS_LIST(X)                                    \
  X(remote_addr, "REMOTE_ADDR")                                                \
  X(remote_host, "REMOTE_HOST")                                                \
  X(remote_port, "REMOTE_PORT")                                                \
  X(document_root, "DOCUMENT_ROOT")                                            \
  X(path_info, "PATH_INFO")                                                    \
  X(php_self, "PHP_SELF")                                                      \
  X(document_uri, "DOCUMENT_URI")                                              \
  X(script_filename, "SCRIPT_FILENAME")                                        \
  X(script_name, "SCRIPT_NAME")                                                \
  X(https, "HTTPS")                                                            \
  X(httpsLowercase, "https")                                                   \
  X(httpLowercase, "http")                                                     \
  X(ssl_protocol, "SSL_PROTOCOL")                                              \
  X(request_scheme, "REQUEST_SCHEME")                                          \
  X(server_name, "SERVER_NAME")                                                \
  X(server_port, "SERVER_PORT")                                                \
  X(server_addr, "SERVER_ADDR")                                                \
  X(content_length, "CONTENT_LENGTH")                                          \
  X(server_protocol, "SERVER_PROTOCOL")                                        \
  X(http_host, "HTTP_HOST")                                                    \
  X(request_uri, "REQUEST_URI")                                                \
  X(ssl_cipher, "SSL_CIPHER")                                                  \
  X(server_software, "SERVER_SOFTWARE")                                        \
  X(frankenphp, "FrankenPHP")                                                  \
  X(gateway_interface, "GATEWAY_INTERFACE")                                    \
  X(cgi11, "CGI/1.1")                                                          \
  X(auth_type, "AUTH_TYPE")                                                    \
  X(remote_ident, "REMOTE_IDENT")                                              \
  X(content_type, "CONTENT_TYPE")                                              \
  X(path_translated, "PATH_TRANSLATED")                                        \
  X(query_string, "QUERY_STRING")                                              \
  X(remote_user, "REMOTE_USER")                                                \
  X(request_method, "REQUEST_METHOD")                                          \
  X(tls1, "TLSv1")                                                             \
  X(tls11, "TLSv1.1")                                                          \
  X(tls12, "TLSv1.2")                                                          \
  X(tls13, "TLSv1.3")                                                          \
  X(session, "_SESSION")                                                       \
  X(on, "on")                                                                  \
  X(empty, "")

typedef struct frankenphp_interned_strings_t {
#define F_DEFINE_STRUCT_FIELD(name, str) zend_string *name;
  FRANKENPHP_INTERNED_STRINGS_LIST(F_DEFINE_STRUCT_FIELD)
#undef F_DEFINE_STRUCT_FIELD
} frankenphp_interned_strings_t;

extern frankenphp_interned_strings_t frankenphp_strings;

typedef struct frankenphp_version {
  unsigned char major_version;
  unsigned char minor_version;
  unsigned char release_version;
  const char *extra_version;
  const char *version;
  unsigned long version_id;
} frankenphp_version;
frankenphp_version frankenphp_get_version();

typedef struct frankenphp_config {
  bool zts;
  bool zend_signals;
  bool zend_max_execution_timers;
} frankenphp_config;
frankenphp_config frankenphp_get_config();

int frankenphp_new_main_thread(int num_threads);
bool frankenphp_new_php_thread(uintptr_t thread_index);

bool frankenphp_shutdown_dummy_request(void);
void frankenphp_update_local_thread_context(bool is_worker);

int frankenphp_execute_script_cli(char *script, int argc, char **argv,
                                  bool eval);

void frankenphp_register_known_variable(zend_string *z_key, char *value,
                                        size_t val_len, zval *track_vars_array);
void frankenphp_register_variable_safe(char *key, char *var, size_t val_len,
                                       zval *track_vars_array);
void frankenphp_register_server_vars(zval *track_vars_array,
                                     frankenphp_server_vars vars);
void frankenphp_add_to_prepared_env(char *name, size_t name_len, char *val,
                                    size_t val_len, size_t size);

zend_string *frankenphp_init_persistent_string(const char *string, size_t len);
int frankenphp_get_current_memory_limit();

typedef struct {
  size_t last_memory_usage;
} frankenphp_thread_metrics;

void frankenphp_init_thread_metrics(int max_threads);
void frankenphp_destroy_thread_metrics(void);
void frankenphp_init_mailboxes(int max_threads, bool watch);
void frankenphp_destroy_mailboxes(void);
void frankenphp_mailbox_wake(uintptr_t index);
size_t frankenphp_get_thread_memory_usage(uintptr_t thread_index);

/* Best-effort force-kill primitives. The slot is populated by each PHP
 * thread at boot (an internal helper calls back into Go via
 * go_frankenphp_store_force_kill_slot) and lives in the Go-side phpThread.
 * force_kill_thread interrupts the Zend VM at the next opcode boundary;
 * on POSIX it also delivers SIGRTMIN+3 to the target thread, on Windows
 * it calls CancelSynchronousIo + QueueUserAPC. release_thread drops any
 * OS-owned resource tied to the slot (currently the Windows thread
 * handle). */
void frankenphp_force_kill_thread(force_kill_slot slot);
void frankenphp_release_thread_for_kill(force_kill_slot slot);

/* Outcome of go_mercure_publish(). INVALID_UPDATE and PUBLISH_FAILED carry a
 * malloc'ed message the caller must free, INVALID_UPDATE the position of the
 * argument at fault. */
typedef enum {
  FRANKENPHP_MERCURE_OK = 0,
  FRANKENPHP_MERCURE_NO_HUB = 1,
  FRANKENPHP_MERCURE_INVALID_UPDATE = 2,
  FRANKENPHP_MERCURE_PUBLISH_FAILED = 3,
  FRANKENPHP_MERCURE_UNSUPPORTED = 4,
} frankenphp_mercure_status;

typedef enum {
  FRANKENPHP_READ_POST_OK = 0,
  FRANKENPHP_READ_POST_TOO_LARGE = 1,
  FRANKENPHP_READ_POST_INCOMPLETE = 2,
} frankenphp_read_post_error;

/* Background worker primitives. */
intptr_t frankenphp_set_background_worker_and_get_stop_sock(void);
void frankenphp_close_sock(intptr_t s);
void frankenphp_worker_close_stop_sock(intptr_t s);
void frankenphp_worker_signal_task(intptr_t s);
int frankenphp_task_chan_open(intptr_t fds[2]);
void frankenphp_task_chan_signal(intptr_t fd0, intptr_t fd1, int side);
void frankenphp_task_chan_consume(intptr_t fd);
void frankenphp_vars_to_request(zval *return_value, HashTable *table);
void frankenphp_vars_free(HashTable *table);
void frankenphp_vars_release(HashTable *table);
void frankenphp_vars_forget_copies(void);

/* Results of go_frankenphp_read_task. */
enum {
  FRANKENPHP_TASK_READ_UPDATE,
  /* the task is over: completed, unless the reason it failed for comes with
   * it */
  FRANKENPHP_TASK_READ_OVER,
  FRANKENPHP_TASK_READ_PENDING,
};

/* How a side ends a task, see go_frankenphp_task_receiver_close: the receiver
 * completes it, aborts it, or lets go of it without a word. The sender only
 * abandons it, whatever it says. */
enum {
  FRANKENPHP_TASK_COMPLETE,
  FRANKENPHP_TASK_ABORT,
  FRANKENPHP_TASK_LET_GO,
};

/* What a task that can't be sent, or that failed, throws, see
 * frankenphp_task_throw. */
enum {
  FRANKENPHP_TASK_THROW_MISUSE,
  FRANKENPHP_TASK_THROW_NO_RECEIVER,
  FRANKENPHP_TASK_THROW_QUEUE_FULL,
  FRANKENPHP_TASK_THROW_PICKUP_TIMEOUT,
  FRANKENPHP_TASK_THROW_CANCELLED,
  FRANKENPHP_TASK_THROW_ABORTED,
};

/* Where a background worker parks its thread, see
 * go_frankenphp_background_worker_park: on its handle, which ready() and a
 * receive() returning null do for a script about to wait there, or on its
 * mailbox, where BackgroundWorker::wait() waits itself. */
enum {
  FRANKENPHP_PARK_ON_HANDLE,
  FRANKENPHP_PARK_ON_MAILBOX,
};

/* What it answers: the thread is parked, tasks are queued so it has nothing
 * to wait for, or it is drained. */
enum {
  FRANKENPHP_PARK_PARKED,
  FRANKENPHP_PARK_READY,
  FRANKENPHP_PARK_DRAINED,
};

void register_extensions(zend_module_entry **m, int len);

// This function is exported for use by extensions, as proposed in PR #2305
uintptr_t frankenphp_thread_index(void);

#endif
