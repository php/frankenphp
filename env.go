package frankenphp

// #include "frankenphp.h"
// #include "frankenphp_types.h"
import "C"
import (
	"os"
	"slices"
	"strings"
)

var lengthOfEnv = 0

//export go_init_os_env
func go_init_os_env(mainThreadEnv *C.zend_array) {
	fullEnv := os.Environ()
	lengthOfEnv = len(fullEnv)

	for _, envVar := range fullEnv {
		key, val, _ := strings.Cut(envVar, "=")
		// FrankenPHP alone sets them, see newWorker()
		if slices.Contains(reservedEnv[:], key+"\x00") {
			continue
		}
		zkey := newPersistentZendString(key)
		zStr := newPersistentZendString(val)
		C.__hash_update_string__(mainThreadEnv, zkey, zStr)
	}
}
