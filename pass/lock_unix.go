//go:build !windows

package pass

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func lockServer(encodedServerURL string) (func(), error) {
	key := filepath.Join(getPassDir(), PASS_FOLDER, encodedServerURL)
	lockPath := filepath.Join(os.TempDir(), fmt.Sprintf("docker-credential-pass-%x.lock", sha256.Sum256([]byte(key))))
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
