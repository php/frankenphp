/* This is a generated file, edit the .stub.php file instead.
 * Stub hash: 31e6cdb6e57ec2b216dd4096fafb04fe6f940635 */

#include "zend_attributes.h"
ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_frankenphp_handle_request, 0, 1, _IS_BOOL, 0)
	ZEND_ARG_TYPE_INFO(0, callback, IS_CALLABLE, 0)
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_headers_send, 0, 0, IS_LONG, 0)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, status, IS_LONG, 0, "200")
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_frankenphp_finish_request, 0, 0, _IS_BOOL, 0)
ZEND_END_ARG_INFO()

#define arginfo_fastcgi_finish_request arginfo_frankenphp_finish_request

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_frankenphp_request_headers, 0, 0, IS_ARRAY, 0)
ZEND_END_ARG_INFO()

#define arginfo_apache_request_headers arginfo_frankenphp_request_headers

#define arginfo_getallheaders arginfo_frankenphp_request_headers

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_MASK_EX(arginfo_frankenphp_response_headers, 0, 0, MAY_BE_ARRAY|MAY_BE_BOOL)
ZEND_END_ARG_INFO()

#define arginfo_apache_response_headers arginfo_frankenphp_response_headers

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_mercure_publish, 0, 1, IS_STRING, 0)
	ZEND_ARG_TYPE_MASK(0, topics, MAY_BE_STRING|MAY_BE_ARRAY, NULL)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, data, IS_STRING, 0, "\'\'")
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, private, _IS_BOOL, 0, "false")
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, id, IS_STRING, 1, "null")
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, type, IS_STRING, 1, "null")
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, retry, IS_LONG, 1, "null")
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_frankenphp_log, 0, 1, IS_VOID, 0)
	ZEND_ARG_TYPE_INFO(0, message, IS_STRING, 0)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, level, IS_LONG, 0, "0")
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, context, IS_ARRAY, 0, "[]")
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_FrankenPHP_get_vars, 0, 1, IS_ARRAY, 0)
	ZEND_ARG_TYPE_INFO(0, namespace, IS_STRING, 0)
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_OBJ_INFO_EX(arginfo_FrankenPHP_send_task, 0, 2, FrankenPHP\\SentTask, 0)
	ZEND_ARG_TYPE_INFO(0, namespace, IS_STRING, 0)
	ZEND_ARG_TYPE_INFO(0, payload, IS_ARRAY, 0)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, pickupTimeout, IS_DOUBLE, 1, "30.0")
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_INFO_EX(arginfo_class_FrankenPHP_BackgroundWorker___construct, 0, 0, 0)
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_OBJ_INFO_EX(arginfo_class_FrankenPHP_BackgroundWorker_current, 0, 0, FrankenPHP\\BackgroundWorker, 0)
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_class_FrankenPHP_BackgroundWorker_getName, 0, 0, IS_STRING, 0)
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_class_FrankenPHP_BackgroundWorker_ready, 0, 0, IS_VOID, 0)
ZEND_END_ARG_INFO()

#define arginfo_class_FrankenPHP_BackgroundWorker_isRunning arginfo_frankenphp_finish_request

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_class_FrankenPHP_BackgroundWorker_wait, 0, 0, _IS_BOOL, 0)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, timeout, IS_DOUBLE, 1, "null")
ZEND_END_ARG_INFO()

#define arginfo_class_FrankenPHP_BackgroundWorker_getStream arginfo_class_FrankenPHP_BackgroundWorker___construct

#define arginfo_class_FrankenPHP_BackgroundWorker_getNamespaces arginfo_frankenphp_request_headers

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_class_FrankenPHP_BackgroundWorker_setVars, 0, 2, IS_VOID, 0)
	ZEND_ARG_TYPE_INFO(0, namespace, IS_STRING, 0)
	ZEND_ARG_TYPE_INFO(0, vars, IS_ARRAY, 0)
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_OBJ_INFO_EX(arginfo_class_FrankenPHP_BackgroundWorker_receive, 0, 0, FrankenPHP\\ReceivedTask, 1)
ZEND_END_ARG_INFO()

#define arginfo_class_FrankenPHP_SentTask___construct arginfo_class_FrankenPHP_BackgroundWorker___construct

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_class_FrankenPHP_SentTask_read, 0, 0, IS_ARRAY, 1)
ZEND_END_ARG_INFO()

#define arginfo_class_FrankenPHP_SentTask_getStream arginfo_class_FrankenPHP_BackgroundWorker___construct

#define arginfo_class_FrankenPHP_SentTask_abandon arginfo_class_FrankenPHP_BackgroundWorker_ready

#define arginfo_class_FrankenPHP_SentTask_detach arginfo_class_FrankenPHP_BackgroundWorker_ready

#define arginfo_class_FrankenPHP_ReceivedTask___construct arginfo_class_FrankenPHP_BackgroundWorker___construct

#define arginfo_class_FrankenPHP_ReceivedTask_getPayload arginfo_frankenphp_request_headers

#define arginfo_class_FrankenPHP_ReceivedTask_getNamespace arginfo_class_FrankenPHP_BackgroundWorker_getName

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_class_FrankenPHP_ReceivedTask_update, 0, 1, _IS_BOOL, 0)
	ZEND_ARG_TYPE_INFO(0, data, IS_ARRAY, 0)
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_class_FrankenPHP_ReceivedTask_complete, 0, 0, _IS_BOOL, 0)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, data, IS_ARRAY, 1, "null")
ZEND_END_ARG_INFO()

#define arginfo_class_FrankenPHP_ReceivedTask_abort arginfo_class_FrankenPHP_BackgroundWorker_ready

#define arginfo_class_FrankenPHP_ReceivedTask_getStream arginfo_class_FrankenPHP_BackgroundWorker___construct

ZEND_FUNCTION(frankenphp_handle_request);
ZEND_FUNCTION(headers_send);
ZEND_FUNCTION(frankenphp_finish_request);
ZEND_FUNCTION(frankenphp_request_headers);
ZEND_FUNCTION(frankenphp_response_headers);
ZEND_FUNCTION(mercure_publish);
ZEND_FUNCTION(frankenphp_log);
ZEND_FUNCTION(FrankenPHP_get_vars);
ZEND_FUNCTION(FrankenPHP_send_task);
ZEND_METHOD(FrankenPHP_BackgroundWorker, __construct);
ZEND_METHOD(FrankenPHP_BackgroundWorker, current);
ZEND_METHOD(FrankenPHP_BackgroundWorker, getName);
ZEND_METHOD(FrankenPHP_BackgroundWorker, ready);
ZEND_METHOD(FrankenPHP_BackgroundWorker, isRunning);
ZEND_METHOD(FrankenPHP_BackgroundWorker, wait);
ZEND_METHOD(FrankenPHP_BackgroundWorker, getStream);
ZEND_METHOD(FrankenPHP_BackgroundWorker, getNamespaces);
ZEND_METHOD(FrankenPHP_BackgroundWorker, setVars);
ZEND_METHOD(FrankenPHP_BackgroundWorker, receive);
ZEND_METHOD(FrankenPHP_SentTask, __construct);
ZEND_METHOD(FrankenPHP_SentTask, read);
ZEND_METHOD(FrankenPHP_SentTask, getStream);
ZEND_METHOD(FrankenPHP_SentTask, abandon);
ZEND_METHOD(FrankenPHP_SentTask, detach);
ZEND_METHOD(FrankenPHP_ReceivedTask, __construct);
ZEND_METHOD(FrankenPHP_ReceivedTask, getPayload);
ZEND_METHOD(FrankenPHP_ReceivedTask, getNamespace);
ZEND_METHOD(FrankenPHP_ReceivedTask, update);
ZEND_METHOD(FrankenPHP_ReceivedTask, complete);
ZEND_METHOD(FrankenPHP_ReceivedTask, abort);
ZEND_METHOD(FrankenPHP_ReceivedTask, getStream);

static const zend_function_entry ext_functions[] = {
	ZEND_FE(frankenphp_handle_request, arginfo_frankenphp_handle_request)
	ZEND_FE(headers_send, arginfo_headers_send)
	ZEND_FE(frankenphp_finish_request, arginfo_frankenphp_finish_request)
#if (PHP_VERSION_ID >= 80400)
	ZEND_RAW_FENTRY("fastcgi_finish_request", zif_frankenphp_finish_request, arginfo_fastcgi_finish_request, 0, NULL, NULL)
#else
	ZEND_RAW_FENTRY("fastcgi_finish_request", zif_frankenphp_finish_request, arginfo_fastcgi_finish_request, 0)
#endif
	ZEND_FE(frankenphp_request_headers, arginfo_frankenphp_request_headers)
#if (PHP_VERSION_ID >= 80400)
	ZEND_RAW_FENTRY("apache_request_headers", zif_frankenphp_request_headers, arginfo_apache_request_headers, 0, NULL, NULL)
#else
	ZEND_RAW_FENTRY("apache_request_headers", zif_frankenphp_request_headers, arginfo_apache_request_headers, 0)
#endif
#if (PHP_VERSION_ID >= 80400)
	ZEND_RAW_FENTRY("getallheaders", zif_frankenphp_request_headers, arginfo_getallheaders, 0, NULL, NULL)
#else
	ZEND_RAW_FENTRY("getallheaders", zif_frankenphp_request_headers, arginfo_getallheaders, 0)
#endif
	ZEND_FE(frankenphp_response_headers, arginfo_frankenphp_response_headers)
#if (PHP_VERSION_ID >= 80400)
	ZEND_RAW_FENTRY("apache_response_headers", zif_frankenphp_response_headers, arginfo_apache_response_headers, 0, NULL, NULL)
#else
	ZEND_RAW_FENTRY("apache_response_headers", zif_frankenphp_response_headers, arginfo_apache_response_headers, 0)
#endif
	ZEND_FE(mercure_publish, arginfo_mercure_publish)
	ZEND_FE(frankenphp_log, arginfo_frankenphp_log)
#if (PHP_VERSION_ID >= 80400)
	ZEND_RAW_FENTRY(ZEND_NS_NAME("FrankenPHP", "get_vars"), zif_FrankenPHP_get_vars, arginfo_FrankenPHP_get_vars, 0, NULL, NULL)
#else
	ZEND_RAW_FENTRY(ZEND_NS_NAME("FrankenPHP", "get_vars"), zif_FrankenPHP_get_vars, arginfo_FrankenPHP_get_vars, 0)
#endif
#if (PHP_VERSION_ID >= 80400)
#if (PHP_VERSION_ID >= 80500)
	ZEND_RAW_FENTRY(ZEND_NS_NAME("FrankenPHP", "send_task"), zif_FrankenPHP_send_task, arginfo_FrankenPHP_send_task, ZEND_ACC_NODISCARD, NULL, NULL)
#elif (PHP_VERSION_ID >= 80400)
	ZEND_RAW_FENTRY(ZEND_NS_NAME("FrankenPHP", "send_task"), zif_FrankenPHP_send_task, arginfo_FrankenPHP_send_task, 0, NULL, NULL)
#endif
#else
	ZEND_RAW_FENTRY(ZEND_NS_NAME("FrankenPHP", "send_task"), zif_FrankenPHP_send_task, arginfo_FrankenPHP_send_task, 0)
#endif
	ZEND_FE_END
};

static const zend_function_entry class_FrankenPHP_BackgroundWorker_methods[] = {
	ZEND_ME(FrankenPHP_BackgroundWorker, __construct, arginfo_class_FrankenPHP_BackgroundWorker___construct, ZEND_ACC_PRIVATE)
	ZEND_ME(FrankenPHP_BackgroundWorker, current, arginfo_class_FrankenPHP_BackgroundWorker_current, ZEND_ACC_PUBLIC|ZEND_ACC_STATIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, getName, arginfo_class_FrankenPHP_BackgroundWorker_getName, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, ready, arginfo_class_FrankenPHP_BackgroundWorker_ready, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, isRunning, arginfo_class_FrankenPHP_BackgroundWorker_isRunning, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, wait, arginfo_class_FrankenPHP_BackgroundWorker_wait, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, getStream, arginfo_class_FrankenPHP_BackgroundWorker_getStream, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, getNamespaces, arginfo_class_FrankenPHP_BackgroundWorker_getNamespaces, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, setVars, arginfo_class_FrankenPHP_BackgroundWorker_setVars, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_BackgroundWorker, receive, arginfo_class_FrankenPHP_BackgroundWorker_receive, ZEND_ACC_PUBLIC)
	ZEND_FE_END
};

static const zend_function_entry class_FrankenPHP_SentTask_methods[] = {
	ZEND_ME(FrankenPHP_SentTask, __construct, arginfo_class_FrankenPHP_SentTask___construct, ZEND_ACC_PRIVATE)
	ZEND_ME(FrankenPHP_SentTask, read, arginfo_class_FrankenPHP_SentTask_read, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_SentTask, getStream, arginfo_class_FrankenPHP_SentTask_getStream, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_SentTask, abandon, arginfo_class_FrankenPHP_SentTask_abandon, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_SentTask, detach, arginfo_class_FrankenPHP_SentTask_detach, ZEND_ACC_PUBLIC)
	ZEND_FE_END
};

static const zend_function_entry class_FrankenPHP_ReceivedTask_methods[] = {
	ZEND_ME(FrankenPHP_ReceivedTask, __construct, arginfo_class_FrankenPHP_ReceivedTask___construct, ZEND_ACC_PRIVATE)
	ZEND_ME(FrankenPHP_ReceivedTask, getPayload, arginfo_class_FrankenPHP_ReceivedTask_getPayload, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_ReceivedTask, getNamespace, arginfo_class_FrankenPHP_ReceivedTask_getNamespace, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_ReceivedTask, update, arginfo_class_FrankenPHP_ReceivedTask_update, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_ReceivedTask, complete, arginfo_class_FrankenPHP_ReceivedTask_complete, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_ReceivedTask, abort, arginfo_class_FrankenPHP_ReceivedTask_abort, ZEND_ACC_PUBLIC)
	ZEND_ME(FrankenPHP_ReceivedTask, getStream, arginfo_class_FrankenPHP_ReceivedTask_getStream, ZEND_ACC_PUBLIC)
	ZEND_FE_END
};

static void register_frankenphp_symbols(int module_number)
{
	REGISTER_LONG_CONSTANT("FRANKENPHP_LOG_LEVEL_DEBUG", -4, CONST_PERSISTENT);
	REGISTER_LONG_CONSTANT("FRANKENPHP_LOG_LEVEL_INFO", 0, CONST_PERSISTENT);
	REGISTER_LONG_CONSTANT("FRANKENPHP_LOG_LEVEL_WARN", 4, CONST_PERSISTENT);
	REGISTER_LONG_CONSTANT("FRANKENPHP_LOG_LEVEL_ERROR", 8, CONST_PERSISTENT);


	zend_string *attribute_name_NoDiscard_func_frankenphp_send_task_0 = zend_string_init_interned("NoDiscard", sizeof("NoDiscard") - 1, true);
	zend_attribute *attribute_NoDiscard_func_frankenphp_send_task_0 = zend_add_function_attribute(zend_hash_str_find_ptr(CG(function_table), "frankenphp\\send_task", sizeof("frankenphp\\send_task") - 1), attribute_name_NoDiscard_func_frankenphp_send_task_0, 1);
	zend_string_release_ex(attribute_name_NoDiscard_func_frankenphp_send_task_0, true);
	zend_string *attribute_NoDiscard_func_frankenphp_send_task_0_arg0_str = zend_string_init("as dropping the task abandons it, call detach() to let it run on its own", strlen("as dropping the task abandons it, call detach() to let it run on its own"), 1);
	ZVAL_STR(&attribute_NoDiscard_func_frankenphp_send_task_0->args[0].value, attribute_NoDiscard_func_frankenphp_send_task_0_arg0_str);
	attribute_NoDiscard_func_frankenphp_send_task_0->args[0].name = ZSTR_KNOWN(ZEND_STR_MESSAGE);
}

static zend_class_entry *register_class_FrankenPHP_RequestBodyException(zend_class_entry *class_entry_Exception)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "RequestBodyException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_Exception, 0);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_Exception);
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_RequestBodyTooLargeException(zend_class_entry *class_entry_FrankenPHP_RequestBodyException)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "RequestBodyTooLargeException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_FrankenPHP_RequestBodyException, 0);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_FrankenPHP_RequestBodyException);
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_RequestBodyIncompleteException(zend_class_entry *class_entry_FrankenPHP_RequestBodyException)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "RequestBodyIncompleteException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_FrankenPHP_RequestBodyException, 0);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_FrankenPHP_RequestBodyException);
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_TaskException(zend_class_entry *class_entry_RuntimeException)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "TaskException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_RuntimeException, ZEND_ACC_ABSTRACT);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_RuntimeException);
	class_entry->ce_flags |= ZEND_ACC_ABSTRACT;
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_TaskQueueFullException(zend_class_entry *class_entry_FrankenPHP_TaskException)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "TaskQueueFullException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_FrankenPHP_TaskException, ZEND_ACC_FINAL);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_FrankenPHP_TaskException);
	class_entry->ce_flags |= ZEND_ACC_FINAL;
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_TaskPickupTimeoutException(zend_class_entry *class_entry_FrankenPHP_TaskException)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "TaskPickupTimeoutException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_FrankenPHP_TaskException, ZEND_ACC_FINAL);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_FrankenPHP_TaskException);
	class_entry->ce_flags |= ZEND_ACC_FINAL;
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_TaskCancelledException(zend_class_entry *class_entry_FrankenPHP_TaskException)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "TaskCancelledException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_FrankenPHP_TaskException, ZEND_ACC_FINAL);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_FrankenPHP_TaskException);
	class_entry->ce_flags |= ZEND_ACC_FINAL;
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_TaskAbortedException(zend_class_entry *class_entry_FrankenPHP_TaskException)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "TaskAbortedException", NULL);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, class_entry_FrankenPHP_TaskException, ZEND_ACC_FINAL);
#else
	class_entry = zend_register_internal_class_ex(&ce, class_entry_FrankenPHP_TaskException);
	class_entry->ce_flags |= ZEND_ACC_FINAL;
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_BackgroundWorker(void)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "BackgroundWorker", class_FrankenPHP_BackgroundWorker_methods);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, NULL, ZEND_ACC_FINAL|ZEND_ACC_NO_DYNAMIC_PROPERTIES|ZEND_ACC_NOT_SERIALIZABLE);
#else
	class_entry = zend_register_internal_class_ex(&ce, NULL);
	class_entry->ce_flags |= ZEND_ACC_FINAL|ZEND_ACC_NO_DYNAMIC_PROPERTIES|ZEND_ACC_NOT_SERIALIZABLE;
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_SentTask(void)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "SentTask", class_FrankenPHP_SentTask_methods);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, NULL, ZEND_ACC_FINAL|ZEND_ACC_NO_DYNAMIC_PROPERTIES|ZEND_ACC_NOT_SERIALIZABLE);
#else
	class_entry = zend_register_internal_class_ex(&ce, NULL);
	class_entry->ce_flags |= ZEND_ACC_FINAL|ZEND_ACC_NO_DYNAMIC_PROPERTIES|ZEND_ACC_NOT_SERIALIZABLE;
#endif

	return class_entry;
}

static zend_class_entry *register_class_FrankenPHP_ReceivedTask(void)
{
	zend_class_entry ce, *class_entry;

	INIT_NS_CLASS_ENTRY(ce, "FrankenPHP", "ReceivedTask", class_FrankenPHP_ReceivedTask_methods);
#if (PHP_VERSION_ID >= 80400)
	class_entry = zend_register_internal_class_with_flags(&ce, NULL, ZEND_ACC_FINAL|ZEND_ACC_NO_DYNAMIC_PROPERTIES|ZEND_ACC_NOT_SERIALIZABLE);
#else
	class_entry = zend_register_internal_class_ex(&ce, NULL);
	class_entry->ce_flags |= ZEND_ACC_FINAL|ZEND_ACC_NO_DYNAMIC_PROPERTIES|ZEND_ACC_NOT_SERIALIZABLE;
#endif

	return class_entry;
}
