//go:build !windows

package pass

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/docker/docker-credential-helpers/credentials"
)

func TestPassHelper(t *testing.T) {
	creds := &credentials.Credentials{
		ServerURL: "https://foobar.example.com:2376/v1",
		Username:  "nothing",
		Secret:    "isthebestmeshuggahalbum",
	}

	helper := Pass{}
	if err := helper.checkInitialized(); err != nil {
		t.Error(err)
	}

	if err := helper.Add(creds); err != nil {
		t.Error(err)
	}

	u, s, err := helper.Get(creds.ServerURL)
	if err != nil {
		t.Error(err)
	}
	if u != creds.Username {
		t.Errorf("invalid username %s", u)
	}
	if s != creds.Secret {
		t.Errorf("invalid secret: %s", s)
	}

	if err := helper.Delete(creds.ServerURL); err != nil {
		t.Error(err)
	}
	if _, _, err := helper.Get(creds.ServerURL); !credentials.IsErrCredentialsNotFound(err) {
		t.Errorf("expected credentials not found, actual: %v", err)
	}
}

func TestPassHelperCheckInit(t *testing.T) {
	helper := Pass{}
	if v := helper.CheckInitialized(); !v {
		t.Errorf("expected true, actual: %v", v)
	}
}

func TestPassHelperList(t *testing.T) {
	creds := []*credentials.Credentials{
		{
			ServerURL: "https://foobar.example.com:2376/v1",
			Username:  "foo",
			Secret:    "isthebestmeshuggahalbum",
		},
		{
			ServerURL: "https://foobar.example.com:2375/v1",
			Username:  "bar",
			Secret:    "isthebestmeshuggahalbum",
		},
	}

	helper := Pass{}
	if err := helper.checkInitialized(); err != nil {
		t.Error(err)
	}

	for _, cred := range creds {
		if err := helper.Add(cred); err != nil {
			t.Error(err)
		}
	}

	credsList, err := helper.List()
	if err != nil {
		t.Error(err)
	}
	for server, username := range credsList {
		if !strings.HasSuffix(server, "2376/v1") && !strings.HasSuffix(server, "2375/v1") {
			t.Errorf("invalid url: %s", server)
		}
		if username != "foo" && username != "bar" {
			t.Errorf("invalid username: %v", username)
		}

		u, s, err := helper.Get(server)
		if err != nil {
			t.Error(err)
		}
		if u != username {
			t.Errorf("invalid username %s", u)
		}
		if s != "isthebestmeshuggahalbum" {
			t.Errorf("invalid secret: %s", s)
		}

		if err := helper.Delete(server); err != nil {
			t.Error(err)
		}
		if _, _, err := helper.Get(server); !credentials.IsErrCredentialsNotFound(err) {
			t.Errorf("expected credentials not found, actual: %v", err)
		}
	}

	credsList, err = helper.List()
	if err != nil {
		t.Error(err)
	}
	if len(credsList) != 0 {
		t.Error("didn't delete all creds?")
	}
}

// TestPassHelperWithEmptyServer verifies that empty directories (servers
// without credentials) are ignored, but still returns credentials for other
// servers.
func TestPassHelperWithEmptyServer(t *testing.T) {
	helper := Pass{}
	if err := helper.checkInitialized(); err != nil {
		t.Error(err)
	}

	creds := []*credentials.Credentials{
		{
			ServerURL: "https://myreqistry.example.com:2375/v1",
			Username:  "foo",
			Secret:    "isthebestmeshuggahalbum",
		},
		{
			ServerURL: "https://index.example.com/v1//access-token",
		},
	}

	t.Cleanup(func() {
		for _, cred := range creds {
			_ = helper.Delete(cred.ServerURL)
		}
	})

	for _, cred := range creds {
		if cred.Username != "" {
			if err := helper.Add(cred); err != nil {
				t.Error(err)
			}
		} else {
			// No credentials; create an empty directory for this server.
			serverURL := encodeServerURL(cred.ServerURL)
			p := path.Join(getPassDir(), PASS_FOLDER, serverURL)
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Error(err)
			}
		}
	}

	credsList, err := helper.List()
	if err != nil {
		t.Error(err)
	}
	if len(credsList) == 0 {
		t.Error("expected credentials to be returned, but got none")
	}
	for _, cred := range creds {
		if cred.Username != "" {
			userName, secret, err := helper.Get(cred.ServerURL)
			if err != nil {
				t.Error(err)
			}
			if userName != cred.Username {
				t.Errorf("expected username %q, actual: %q", cred.Username, userName)
			}
			if secret != cred.Secret {
				t.Errorf("expected secret %q, actual: %q", cred.Secret, secret)
			}
		} else {
			_, _, err := helper.Get(cred.ServerURL)
			if !credentials.IsErrCredentialsNotFound(err) {
				t.Errorf("expected credentials not found, actual: %v", err)
			}
		}
	}
}

func TestMissingCred(t *testing.T) {
	helper := Pass{}
	if _, _, err := helper.Get("garbage"); !credentials.IsErrCredentialsNotFound(err) {
		t.Errorf("expected credentials not found, actual: %v", err)
	}
}

func TestPassHelperReplace(t *testing.T) {
	helper := Pass{}
	serverURL := "https://replace.example.com/v1"
	t.Cleanup(func() {
		if err := helper.Delete(serverURL); err != nil {
			t.Error(err)
		}
	})
	for _, username := range []string{"alice", "zoe"} {
		if err := helper.Add(&credentials.Credentials{
			ServerURL: serverURL,
			Username:  username,
			Secret:    username + "-token",
		}); err != nil {
			t.Fatal(err)
		}
	}
	username, secret, err := helper.Get(serverURL)
	if err != nil {
		t.Fatal(err)
	}
	if username != "zoe" || secret != "zoe-token" {
		t.Errorf("Get returned %q, %q; want zoe, zoe-token", username, secret)
	}
	stored, err := helper.List()
	if err != nil {
		t.Fatal(err)
	}
	if stored[serverURL] != "zoe" {
		t.Errorf("List returned %q; want zoe", stored[serverURL])
	}
}

func setupFakePass(t *testing.T, insertDelay string) string {
	t.Helper()
	storeDir := t.TempDir()
	binDir := t.TempDir()
	script := `#!/bin/sh
set -eu
cmd="$1"
shift
case "$cmd" in
  ls)
    exit 0
    ;;
  insert)
    while [ "$#" -gt 1 ]; do shift; done
    target="$PASSWORD_STORE_DIR/$1.gpg"
    mkdir -p "$(dirname "$target")"
    cat > "$target"
    ` + insertDelay + `
    ;;
  rm)
    while [ "$#" -gt 1 ]; do shift; done
    if [ -e "$PASSWORD_STORE_DIR/$1.gpg" ]; then
      rm -rf "$PASSWORD_STORE_DIR/$1.gpg"
    else
      rm -rf "$PASSWORD_STORE_DIR/$1"
    fi
    ;;
  show)
    cat "$PASSWORD_STORE_DIR/$1.gpg"
    ;;
  *)
    echo "unexpected command: $cmd" >&2
    exit 1
    ;;
esac
`
	passBin := filepath.Join(binDir, "pass")
	if err := os.WriteFile(passBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PASSWORD_STORE_DIR", storeDir)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return storeDir
}

func TestPassHelperAddIgnoresNonGPGEntries(t *testing.T) {
	storeDir := setupFakePass(t, "")
	serverURL := "https://metadata.example.com/v1"
	encoded := encodeServerURL(serverURL)
	serverDir := filepath.Join(storeDir, PASS_FOLDER, encoded)
	if err := os.MkdirAll(filepath.Join(serverDir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	gpgIDPath := filepath.Join(serverDir, ".gpg-id")
	if err := os.WriteFile(gpgIDPath, []byte("7D851EB72D73BDA0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "alice.gpg"), []byte("alice-token"), 0o600); err != nil {
		t.Fatal(err)
	}

	helper := Pass{}
	if err := helper.Add(&credentials.Credentials{
		ServerURL: serverURL,
		Username:  "zoe",
		Secret:    "zoe-token",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(gpgIDPath); err != nil {
		t.Errorf(".gpg-id was removed: %v", err)
	}
	if info, err := os.Stat(filepath.Join(serverDir, "subdir")); err != nil || !info.IsDir() {
		t.Errorf("subdir was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(serverDir, "alice.gpg")); !os.IsNotExist(err) {
		t.Errorf("alice.gpg should have been removed, stat err: %v", err)
	}
	if _, err := os.Stat(filepath.Join(serverDir, "zoe.gpg")); err != nil {
		t.Errorf("zoe.gpg should exist: %v", err)
	}
}

func TestPassHelperAddConcurrent(t *testing.T) {
	storeDir := setupFakePass(t, "sleep 0.1")
	serverURL := "https://concurrent.example.com/v1"
	encoded := encodeServerURL(serverURL)
	serverDir := filepath.Join(storeDir, PASS_FOLDER, encoded)

	helper := Pass{}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, username := range []string{"alice", "zoe"} {
		wg.Add(1)
		go func(user string) {
			defer wg.Done()
			errs <- helper.Add(&credentials.Credentials{
				ServerURL: serverURL,
				Username:  user,
				Secret:    user + "-token",
			})
		}(username)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	entries, err := os.ReadDir(serverDir)
	if err != nil {
		t.Fatal(err)
	}
	var gpgFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".gpg") {
			gpgFiles = append(gpgFiles, e.Name())
		}
	}
	if len(gpgFiles) != 1 {
		t.Fatalf("expected exactly 1 credential file after concurrent Add, got %v", gpgFiles)
	}
}
