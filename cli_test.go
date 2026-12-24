package frankenphp_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dunglas/frankenphp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteScriptCLI(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	cmd := exec.Command("internal/testcli/testcli", "testdata/command.php", "foo", "bar")
	stdoutStderr, err := cmd.CombinedOutput()
	assert.Error(t, err)

	if exitError, ok := errors.AsType[*exec.ExitError](err); ok {
		assert.Equal(t, 3, exitError.ExitCode())
	}

	stdoutStderrStr := string(stdoutStderr)

	assert.Contains(t, stdoutStderrStr, `"foo"`)
	assert.Contains(t, stdoutStderrStr, `"bar"`)
	assert.Contains(t, stdoutStderrStr, "From the CLI")
}

// https://github.com/php/frankenphp/issues/2690
func TestExecuteScriptCLIArgv(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	code := `printf("argv0=%s argc=%d args=%s\n", $argv[0], $argc, json_encode(array_slice($argv, 1)));`
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"script", []string{"testdata/argv.php", "foo", "bar"}, "argv0=testdata/argv.php argc=3 args=[\"foo\",\"bar\"]\n"},
		{"eval", []string{"-r", code, "a", "b"}, "argv0=Standard input code argc=3 args=[\"a\",\"b\"]\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command("internal/testcli/testcli", tt.args...)
			stdoutStderr, err := cmd.CombinedOutput()
			require.NoError(t, err, "output: %s", stdoutStderr)
			assert.Equal(t, tt.want, string(stdoutStderr))
		})
	}
}

// https://github.com/php/frankenphp/issues/2946
func TestExecuteScriptCLIContiguousArgv(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	// argv[0] fills its allocation exactly, so the script path may be allocated right after it
	script := strings.Repeat("./", 25) + "testdata/argv.php"
	cmd := exec.Command("internal/testcli/testcli", script)
	cmd.Args[0] = strings.Repeat("a", 63)
	stdoutStderr, err := cmd.CombinedOutput()
	require.NoError(t, err, "output: %s", stdoutStderr)
	assert.Equal(t, "argv0="+script+" argc=1 args=[]\n", string(stdoutStderr))
}

func TestExecuteCLICode(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	cmd := exec.Command("internal/testcli/testcli", "-r", "echo 'Hello World';")
	stdoutStderr, err := cmd.CombinedOutput()
	assert.NoError(t, err)

	stdoutStderrStr := string(stdoutStderr)
	assert.Equal(t, stdoutStderrStr, `Hello World`)
}

// The CLI must print phpinfo() as plain text, like the CLI SAPI does.
func TestExecuteCLICodePHPInfoAsText(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	cmd := exec.Command("internal/testcli/testcli", "-r", "phpinfo();")
	stdoutStderr, err := cmd.CombinedOutput()
	assert.NoError(t, err)

	stdoutStderrStr := string(stdoutStderr)

	assert.Contains(t, stdoutStderrStr, "PHP Version => ")
	assert.Contains(t, stdoutStderrStr, "FrankenPHP => ")
	assert.Contains(t, stdoutStderrStr, "Go => go")
	assert.Contains(t, stdoutStderrStr, "Go modules")
	assert.Contains(t, stdoutStderrStr, "Module => Version")
	assert.NotContains(t, stdoutStderrStr, "<!DOCTYPE")
	assert.NotContains(t, stdoutStderrStr, "<table>")
	assert.NotContains(t, stdoutStderrStr, "<details>")
}

// `-i` (and any other invocation without a script) is only supported since PHP
// 8.6, where the real CLI SAPI is reused. Older versions must fail cleanly.
func TestExecuteCLIPHPInfo(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	cmd := exec.Command("internal/testcli/testcli", "-i")
	stdoutStderr, err := cmd.CombinedOutput()
	stdoutStderrStr := string(stdoutStderr)

	if frankenphp.Version().VersionID < 80600 {
		assert.Error(t, err)

		if exitError, ok := errors.AsType[*exec.ExitError](err); ok {
			assert.Equal(t, 1, exitError.ExitCode())
		}

		assert.Contains(t, stdoutStderrStr, "this functionality is not available in frankenphp php-cli")

		return
	}

	assert.NoError(t, err, "output: %s", stdoutStderrStr)
	assert.Contains(t, stdoutStderrStr, "PHP Version => "+frankenphp.Version().Version)
}

// Regression test for https://github.com/php/frankenphp/issues/1902. A
// long-running CLI script that installs pcntl_signal handlers must
// receive its own signals reliably
func TestExecuteScriptCLISignals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("pcntl is not available on Windows")
	}
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	cmd := exec.Command("internal/testcli/testcli", "testdata/command-pcntl.php")
	stdoutStderr, err := cmd.CombinedOutput()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) && exitError.ExitCode() == 2 &&
		bytes.Contains(stdoutStderr, []byte("pcntl/posix not fully loaded")) {
		t.Skipf("pcntl/posix not available: %s", stdoutStderr)
	}
	assert.NoError(t, err, "output: %s", stdoutStderr)
	assert.Contains(t, string(stdoutStderr), "ok")
}

// Regression test for https://github.com/php/frankenphp/issues/2558.
func TestCThreadSegfaultAsPID1(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("PID namespaces are only available on Linux")
	}
	useSudo := os.Getenv("FRANKENPHP_TEST_PID_NAMESPACE_WITH_SUDO") == "1"
	testCLIPath, err := filepath.Abs("internal/testcli/testcli")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(testCLIPath); err != nil {
		if useSudo {
			t.Fatalf("internal/testcli/testcli must be compiled for the PID namespace test: %v", err)
		}
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}
	unsharePath, err := exec.LookPath("unshare")
	if err != nil {
		if useSudo {
			t.Fatal("unshare is required for the PID namespace test")
		}
		t.Skip("unshare is not available")
	}
	timeoutPath, err := exec.LookPath("timeout")
	if err != nil {
		t.Fatal("timeout is required for the PID namespace test")
	}
	truePath, err := exec.LookPath("true")
	if err != nil {
		t.Fatal("true is required for the PID namespace test probe")
	}

	var sudo []string
	unshare := []string{unsharePath, "--user", "--map-root-user", "--pid", "--fork", "--kill-child=KILL"}
	if output, err := runPIDNamespaceProbe(append(unshare, truePath)...); err != nil {
		if !useSudo {
			t.Skipf("unprivileged PID namespaces are not available: %v: %s", err, output)
		}

		sudoPath, err := exec.LookPath("sudo")
		if err != nil {
			t.Fatal("sudo was requested for the PID namespace test but was not found")
		}
		sudo = []string{sudoPath, "-n"}
		unshare = []string{unsharePath, "--pid", "--fork", "--kill-child=KILL"}
		if output, err := runPIDNamespaceProbe(slices.Concat(sudo, unshare, []string{truePath})...); err != nil {
			t.Fatalf("failed to create a PID namespace with sudo: %v: %s", err, output)
		}
	}

	// timeout runs inside sudo so its SIGKILL reaches the root-owned process group.
	args := slices.Concat(sudo, []string{timeoutPath, "--signal=KILL", "10"}, unshare, []string{testCLIPath, "--segfault"})
	output, err := exec.Command(args[0], args[1:]...).CombinedOutput()

	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr, "output: %s", output)
	status := exitErr.Sys().(syscall.WaitStatus)
	if status.Signaled() && status.Signal() == syscall.SIGKILL || status.ExitStatus() == 128+int(syscall.SIGKILL) {
		t.Fatalf("FrankenPHP did not exit after the PHP thread segfaulted: %s", output)
	}
	assert.True(t, status.Signaled() && status.Signal() == syscall.SIGSEGV || status.ExitStatus() == 128+int(syscall.SIGSEGV), "expected SIGSEGV, got %v: %s", exitErr, output)
}

func runPIDNamespaceProbe(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()
	if ctx.Err() != nil {
		return output, ctx.Err()
	}
	return output, err
}

func TestExecuteCLIEnvironment(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	t.Setenv("FRANKENPHP_CLI_ENVIRONMENT_TEST", "inherited")
	for _, tt := range []struct {
		name string
		code string
		want string
	}{
		{
			name: "getenv named",
			code: `echo json_encode([getenv($name), getenv($name, true)]);`,
			want: `["inherited","inherited"]`,
		},
		{
			name: "getenv all",
			code: `
$env = getenv();
$localEnv = getenv(null, true);
echo json_encode([is_array($env), $env[$name], is_array($localEnv), $localEnv[$name]]);`,
			want: `[true,"inherited",true,"inherited"]`,
		},
		{
			name: "putenv",
			code: `
$results = [putenv($name . "=changed=value"), getenv($name), getenv($name, true), getenv()[$name]];
$results[] = putenv($name . "=");
$results[] = getenv($name);
$results[] = array_key_exists($name, getenv());
$results[] = putenv($name);
$results[] = getenv($name);
$results[] = getenv($name, true);
$results[] = array_key_exists($name, getenv());
echo json_encode($results);`,
			want: `[true,"changed=value","changed=value","changed=value",true,"",true,true,false,false,false]`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, "internal/testcli/testcli", "-n", "-r", `$name = "FRANKENPHP_CLI_ENVIRONMENT_TEST"; `+tt.code)
			cmd.WaitDelay = time.Second
			output, err := cmd.CombinedOutput()
			require.NoError(t, ctx.Err(), "CLI timed out; output: %s", output)
			require.NoError(t, err, "output: %s", output)
			require.Equal(t, tt.want, string(output))
		})
	}
}

func TestExecuteCLIExtensionDetection(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "internal/testcli/testcli", "-r", `
if (extension_loaded('frankenphp')) {
    frankenphp_handle_request(static function () {});
}
echo json_encode([
    extension_loaded('frankenphp'),
    in_array('frankenphp', get_loaded_extensions(), true),
    extension_loaded('frankenphp-cli'),
    in_array('frankenphp-cli', get_loaded_extensions(), true),
]);
`)
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	require.NoError(t, ctx.Err(), "output: %s", output)
	require.NoError(t, err, "output: %s", output)
	require.Equal(t, "[false,false,true,true]", string(output))
}

func TestExecuteCLIHTTPFunctionsUnavailable(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	for _, tt := range []struct {
		name string
		args string
	}{
		{"getallheaders", ""},
		{"apache_request_headers", ""},
		{"fastcgi_finish_request", ""},
		{"frankenphp_request_headers", ""},
		{"frankenphp_response_headers", ""},
		{"apache_response_headers", ""},
		{"frankenphp_finish_request", ""},
		{"frankenphp_handle_request", "static function () {}"},
		{"headers_send", "103"},
		{"mercure_publish", "'https://example.com/topic', 'test'"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			// Frameworks call these after feature detection. Exposing HTTP
			// callbacks in CLI can access missing Go threads or a foreign SAPI context.
			code := fmt.Sprintf(`
$function = %q;
if (function_exists($function)) {
    $function(%s);
}
var_export(function_exists($function));
`, tt.name, tt.args)
			cmd := exec.CommandContext(ctx, "internal/testcli/testcli", "-r", code)
			cmd.WaitDelay = time.Second
			output, err := cmd.CombinedOutput()
			require.NoError(t, ctx.Err(), "output: %s", output)
			require.NoError(t, err, "output: %s", output)
			require.Equal(t, "false", string(output))
		})
	}
}

func TestExecuteCLILog(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "internal/testcli/testcli", "-r", `
frankenphp_log('hello', FRANKENPHP_LOG_LEVEL_WARN, ['k' => 'v']);
try {
    frankenphp_log('invalid context', FRANKENPHP_LOG_LEVEL_ERROR, ['k' => new stdClass()]);
} catch (RuntimeException $e) {
    echo 'caught';
}
`)
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	require.NoError(t, ctx.Err(), "output: %s", output)
	require.NoError(t, err, "output: %s", output)
	assert.Contains(t, string(output), "WARN hello k=v")
	assert.Contains(t, string(output), "caught")
}

func TestExecuteCLINativeHTTPFunctions(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "internal/testcli/testcli", "-r", `
if (PHP_SAPI !== 'cli') {
    throw new RuntimeException('Expected ordinary CLI');
}
foreach (['header', 'header_remove', 'headers_list', 'headers_sent',
          'http_response_code', 'flush', 'connection_status',
          'connection_aborted', 'ignore_user_abort'] as $function) {
    if (!function_exists($function)) {
        throw new RuntimeException('Missing native function: ' . $function);
    }
}
header('X-CLI-Test: test');
header_remove('X-CLI-Test');
headers_list();
headers_sent();
http_response_code(204);
flush();
connection_status();
connection_aborted();
ignore_user_abort(false);
// Older PHP versions use the embed SAPI rather than the native CLI SAPI.
if (PHP_VERSION_ID >= 80600) {
    foreach (['dl', 'cli_set_process_title', 'cli_get_process_title'] as $function) {
        if (!function_exists($function)) {
            throw new RuntimeException('Missing native CLI function: ' . $function);
        }
    }
}
echo 'ok';
`)
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	require.NoError(t, ctx.Err(), "output: %s", output)
	require.NoError(t, err, "output: %s", output)
	require.Equal(t, "ok", string(output))
}

func TestExecuteScriptCLILifecycle(t *testing.T) {
	const childEnv = "FRANKENPHP_CLI_LIFECYCLE_CHILD"
	if scenario := os.Getenv(childEnv); scenario != "" {
		calls := 1
		switch scenario {
		case "repeated":
			calls = 2
		case "rejected-then-script":
			// Missing -r code is rejected before PHP startup by the pre-8.6
			// emulation, but still installs the module registration hook.
			args := []string{"cli-lifecycle", "-n", "-r"}
			if status := frankenphp.ExecuteScriptCLI(args[0], args); status == 0 {
				t.Fatal("CLI accepted -r without code")
			}
		default:
			t.Fatalf("unknown CLI lifecycle scenario %q", scenario)
		}

		for i := 1; i <= calls; i++ {
			code := fmt.Sprintf(`
if (fstat(STDIN) === false) {
    exit(1);
}
fwrite(STDOUT, "cli stdout %[1]d\n");
fwrite(STDERR, "cli stderr %[1]d\n");
file_put_contents('cli-lifecycle-script-%[1]d', 'executed');
exit(%[2]d);`, i, 20+i)
			args := []string{"cli-lifecycle", "-n", "-r", code}
			if status := frankenphp.ExecuteScriptCLI(args[0], args); status != 20+i {
				t.Fatalf("CLI call %d returned %d, want %d", i, status, 20+i)
			}
			_, err := fmt.Fprintf(os.Stdout, "host stdout %d\n", i)
			require.NoError(t, err)
			_, err = fmt.Fprintf(os.Stderr, "host stderr %d\n", i)
			require.NoError(t, err)
		}
		os.Exit(0)
	}

	for _, scenario := range []string{"repeated", "rejected-then-script"} {
		t.Run(scenario, func(t *testing.T) {
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			// Keep PHP's process-global CLI lifecycle out of server tests, and
			// bound both a recursive-hook crash and a hung child.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, self, "-test.run=^TestExecuteScriptCLILifecycle$")
			cmd.Env = append(os.Environ(), childEnv+"="+scenario)
			cmd.Dir = t.TempDir()
			cmd.WaitDelay = time.Second
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("CLI lifecycle child failed: %v (context: %v)\n%s", err, ctx.Err(), output)
			}
			calls := 1
			if scenario == "repeated" {
				calls = 2
			}
			for i := 1; i <= calls; i++ {
				// Both PHP and its host must retain usable stdio across shutdown.
				for _, stream := range []string{"cli stdout", "cli stderr", "host stdout", "host stderr"} {
					assert.Contains(t, string(output), fmt.Sprintf("%s %d\n", stream, i))
				}
				marker := filepath.Join(cmd.Dir, fmt.Sprintf("cli-lifecycle-script-%d", i))
				if content, err := os.ReadFile(marker); err != nil || string(content) != "executed" {
					t.Fatalf("CLI lifecycle child did not execute script %d: marker %q, error %v\n%s", i, content, err, output)
				}
			}
		})
	}
}

func TestExecuteCLIOpcacheReset(t *testing.T) {
	if _, err := os.Stat("internal/testcli/testcli"); err != nil {
		t.Skip("internal/testcli/testcli has not been compiled, run `cd internal/testcli/ && go build`")
	}

	for _, tt := range []struct {
		name      string
		enableCLI string
		code      string
		want      string
	}{
		{
			name:      "disabled",
			enableCLI: "0",
			code:      `echo json_encode([ini_get('opcache.enable_cli'), opcache_reset()]);`,
			want:      `["0",false]`,
		},
		{
			name:      "enabled",
			enableCLI: "1",
			// Native reset schedules a restart at request shutdown, not an
			// immediate cache flush. Inspecting the pending flag needs no fixture.
			code: `
$before = opcache_get_status(false);
$reset = opcache_reset();
$after = opcache_get_status(false);
echo json_encode([ini_get('opcache.enable_cli'), $before['opcache_enabled'],
    $before['restart_pending'], $reset, $after['restart_pending']]);`,
			want: `["1",true,false,true,true]`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// The emulated CLI (PHP < 8.6) does not parse -d or -n. Use an
			// isolated INI instead, including an empty scan directory.
			iniPath := filepath.Join(t.TempDir(), "php.ini")
			t.Setenv("PHPRC", iniPath)
			t.Setenv("PHP_INI_SCAN_DIR", t.TempDir())
			ini := "opcache.enable=1\nopcache.enable_cli=" + tt.enableCLI + "\n" +
				"opcache.file_cache_only=0\nopcache.restrict_api=\nopcache.jit=disable\n"
			code := `
if (!extension_loaded('Zend OPcache')) {
    fwrite(STDERR, "OPcache is not loaded\n");
    exit(77);
}
` + tt.code

			// PHP 8.5+ includes OPcache; older builds may link it statically
			// or provide a shared extension. Do not load a static extension twice.
			for _, shared := range []bool{false, true} {
				config := ini
				if shared {
					config += "zend_extension=opcache\n"
				}
				require.NoError(t, os.WriteFile(iniPath, []byte(config), 0o600))

				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				cmd := exec.CommandContext(ctx, "internal/testcli/testcli", "-r", code)
				cmd.WaitDelay = time.Second
				output, err := cmd.CombinedOutput()
				cancel()
				if exitError, ok := errors.AsType[*exec.ExitError](err); ok && exitError.ExitCode() == 77 {
					if shared {
						t.Skipf("OPcache is unavailable, including as a shared extension: %s", output)
					}
					continue
				}
				require.NoError(t, err, "output: %s", output)
				require.Equal(t, tt.want, string(output))
				return
			}
		})
	}
}

func ExampleExecuteScriptCLI() {
	if len(os.Args) <= 1 {
		log.Println("Usage: my-program script.php")
		os.Exit(1)
	}

	os.Exit(frankenphp.ExecuteScriptCLI(os.Args[0], os.Args))
}
