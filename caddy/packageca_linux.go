package caddy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/caddyserver/caddy/v2"
	caddycmd "github.com/caddyserver/caddy/v2/cmd"
	"github.com/smallstep/truststore"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"
)

const packageCAExists = 3

var packageCAFiles = [...]string{"root.crt", "root.key", "intermediate.crt", "intermediate.key"}

func init() {
	caddycmd.RegisterCommand(caddycmd.Command{
		Name:  "install-package-ca",
		Short: "Provisions and trusts the Linux package's local CA",
		CobraFunc: func(cmd *cobra.Command) {
			cmd.Hidden = true
			cmd.Args = cobra.NoArgs
			publish := cmd.Flags().Bool("publish", false, "Publish the inherited CA files as the service account")
			cmd.RunE = caddycmd.WrapCommandFuncForCobra(func(_ caddycmd.Flags) (int, error) {
				ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
				defer stop()

				if *publish {
					err := publishPackageCA(ctx)
					if errors.Is(err, os.ErrExist) {
						cmd.SilenceErrors = true
						return packageCAExists, nil
					}
					return 0, err
				}
				return 0, installPackageCA(ctx)
			})
		},
	})
}

// Leftovers hold the CA private keys, but cleanup must not change the command's outcome.
func removePackageCAStage(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		caddy.Log().Warn("failed to remove staged local CA files", zap.String("path", dir), zap.Error(err))
	}
}

func installPackageCA(ctx context.Context) error {
	stage, err := os.MkdirTemp("/run", "frankenphp-install-")
	if err != nil {
		return err
	}
	defer removePackageCAStage(stage)

	// Validate provisions the built-in PKI without starting any apps or listeners.
	err = caddy.Validate(&caddy.Config{
		StorageRaw: json.RawMessage(fmt.Sprintf(`{"module":"file_system","root":%q}`, stage)),
		AppsRaw:    caddy.ModuleMap{"pki": json.RawMessage(`{}`)},
	})
	if err != nil {
		return err
	}
	local := filepath.Join(stage, "pki", "authorities", "local")
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	u, err := user.Lookup("frankenphp")
	if err != nil {
		return fmt.Errorf("looking up frankenphp: %w", err)
	}
	uid, uidErr := strconv.ParseUint(u.Uid, 10, 32)
	gid, gidErr := strconv.ParseUint(u.Gid, 10, 32)
	if uidErr != nil || gidErr != nil || uid == 0 || !filepath.IsAbs(u.HomeDir) {
		return errors.New("invalid frankenphp service account")
	}
	put := exec.CommandContext(ctx, exe, "install-package-ca", "--publish")
	put.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
	put.Env = []string{"HOME=" + u.HomeDir}
	put.Dir = "/"
	put.Cancel = func() error { return put.Process.Signal(syscall.SIGTERM) }
	// Do not let a stuck child hang the package transaction.
	put.WaitDelay = 3 * time.Second
	put.Stderr = os.Stderr
	for _, name := range packageCAFiles {
		f, err := os.Open(filepath.Join(local, name))
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		put.ExtraFiles = append(put.ExtraFiles, f)
	}
	if err := put.Run(); err != nil {
		if status, ok := errors.AsType[*exec.ExitError](err); ok && status.ExitCode() == packageCAExists {
			return nil
		}
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return truststore.InstallFile(filepath.Join(local, "root.crt"),
		truststore.WithDebug(), truststore.WithFirefox(), truststore.WithJava())
}

func publishPackageCA(ctx context.Context) error {
	if os.Geteuid() == 0 {
		return errors.New("cannot publish the CA into the service home as root")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".local", "share", "caddy", "pki", "authorities")
	local := filepath.Join(dir, "local")
	if _, err := os.Lstat(local); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, ".install-")
	if err != nil {
		return err
	}
	defer removePackageCAStage(tmp)
	for i, name := range packageCAFiles {
		f := os.NewFile(uintptr(3+i), name) // exec.Cmd.ExtraFiles starts at fd 3.
		data, err := io.ReadAll(f)
		_ = f.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err = unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, local, unix.RENAME_NOREPLACE)
	if err != nil {
		// Fall back for filesystems that do not support renameat2 flags
		// (some NFS, FUSE or overlay setups return EINVAL, ENOSYS or ENOTSUP).
		if !errors.Is(err, unix.EINVAL) && !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.ENOTSUP) {
			return err
		}
		if _, statErr := os.Lstat(local); statErr == nil {
			return os.ErrExist
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
		err = os.Rename(tmp, local)
	}
	return err
}
