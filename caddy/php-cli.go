package caddy

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/caddyserver/caddy/v2"
	caddycmd "github.com/caddyserver/caddy/v2/cmd"
	"github.com/dunglas/frankenphp"
	"go.uber.org/zap/exp/zapslog"

	"github.com/spf13/cobra"
)

func init() {
	caddycmd.RegisterCommand(caddycmd.Command{
		Name:  "php-cli",
		Usage: "script.php [args ...]",
		Short: "Runs a PHP command",
		Long: `
Executes a PHP script similarly to the CLI SAPI.`,
		CobraFunc: func(cmd *cobra.Command) {
			// PHP_BINARY omits php-cli. Restore it after command registration
			// and before Cobra reads os.Args, including in xcaddy builds.
			if len(os.Args) > 1 && !isCaddyCommand(os.Args[1:]) {
				os.Args = slices.Insert(os.Args, 1, cmd.Name())
			}

			cmd.DisableFlagParsing = true
			cmd.RunE = caddycmd.WrapCommandFuncForCobra(cmdPHPCLI)
		},
	})
}

func isCaddyCommand(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		// Cobra provides these outside Caddy's command registry.
		switch arg {
		case "help", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return true
		case "--":
			return i == 0
		}
		if !strings.HasPrefix(arg, "-") {
			registered, ok := caddycmd.Commands()[arg]
			if !ok || i == 0 || arg == "php-cli" || (args[0] != "-r" && args[0] != "-f") {
				return ok
			}

			// A PHP argument can name a Caddy command. Give Caddy precedence
			// whenever it supports the leading shorthand, without parsing values.
			short := args[0][1:]
			if registered.CobraFunc == nil {
				return registered.Flags != nil && registered.Flags.Lookup(short) != nil
			}
			cmd := &cobra.Command{Use: registered.Name + " " + registered.Usage}
			registered.CobraFunc(cmd)
			return cmd.DisableFlagParsing || cmd.FParseErrWhitelist.UnknownFlags || cmd.HasSubCommands() ||
				cmd.Flags().ShorthandLookup(short) != nil ||
				cmd.PersistentFlags().ShorthandLookup(short) != nil
		}
		flag, _, inline := strings.Cut(arg, "=")
		if i == 0 && (flag == "--help" || flag == "--version" || strings.Trim(flag[1:], "hv") == "") {
			return true
		}
		// Cobra accepts flags before a command. Skip their separate values.
		if !inline && (len(flag) == 2 || strings.HasPrefix(flag, "--")) {
			i++
		}
	}
	return false
}

func cmdPHPCLI(fs caddycmd.Flags) (int, error) {
	// php's cli sapi expects the 0th arg to be the program itself, only filter out 'php-cli' arg
	args := append([]string{os.Args[0]}, os.Args[2:]...)

	if len(args) > 1 {
		args[1] = resolveEmbeddedScript(args[1])
	}

	logger := slog.New(zapslog.NewHandler(caddy.Log().Core(), zapslog.WithName("frankenphp")))
	status := frankenphp.ExecuteScriptCLI(args[0], args, frankenphp.WithLogger(logger))

	os.Exit(status)

	return status, nil
}

// resolveEmbeddedScript resolves relative scripts missing from the working directory,
// including extension-less ones such as bin/console, against the embedded app.
func resolveEmbeddedScript(script string) string {
	if frankenphp.EmbeddedAppPath == "" || strings.HasPrefix(script, "-") || !filepath.IsLocal(script) {
		return script
	}
	if _, err := os.Stat(script); err == nil {
		return script
	}

	embedded := filepath.Join(frankenphp.EmbeddedAppPath, script)
	if _, err := os.Stat(embedded); err != nil {
		return script
	}

	return embedded
}
