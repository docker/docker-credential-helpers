//go:build windows

package wincred

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	winc "github.com/danieljoos/wincred"
	"github.com/docker/docker-credential-helpers/credentials"
)

func TestWinCredHelper(t *testing.T) {
	creds := &credentials.Credentials{
		ServerURL: "https://foobar.docker.io:2376/v1",
		Username:  "foobar",
		Secret:    "foobarbaz",
	}
	creds1 := &credentials.Credentials{
		ServerURL: "https://foobar.docker.io:2376/v2",
		Username:  "foobarbaz",
		Secret:    "foobar",
	}

	helper := Wincred{}

	// check for and remove remaining credentials from previous fail tests
	oldauths, err := helper.List()
	if err != nil {
		t.Fatal(err)
	}

	for k, v := range oldauths {
		if strings.Compare(k, creds.ServerURL) == 0 && strings.Compare(v, creds.Username) == 0 {
			if err := helper.Delete(creds.ServerURL); err != nil {
				t.Fatal(err)
			}
		} else if strings.Compare(k, creds1.ServerURL) == 0 && strings.Compare(v, creds1.Username) == 0 {
			if err := helper.Delete(creds1.ServerURL); err != nil {
				t.Fatal(err)
			}
		}
	}

	// recount for credentials
	oldauths, err = helper.List()
	if err != nil {
		t.Fatal(err)
	}

	if err := helper.Add(creds); err != nil {
		t.Fatal(err)
	}

	username, secret, err := helper.Get(creds.ServerURL)
	if err != nil {
		t.Fatal(err)
	}

	if username != "foobar" {
		t.Fatalf("expected %s, got %s\n", "foobar", username)
	}

	if secret != "foobarbaz" {
		t.Fatalf("expected %s, got %s\n", "foobarbaz", secret)
	}

	auths, err := helper.List()
	if err != nil || len(auths)-len(oldauths) != 1 {
		t.Fatal(err)
	}

	helper.Add(creds1)
	defer helper.Delete(creds1.ServerURL)
	newauths, err := helper.List()
	if err != nil {
		t.Fatal(err)
	}

	if len(newauths)-len(auths) != 1 {
		if err == nil {
			t.Fatalf("Error: len(newauths): %d, len(auths): %d", len(newauths), len(auths))
		}
		t.Fatalf("Error: len(newauths): %d, len(auths): %d\n Error= %v", len(newauths), len(auths), err)
	}

	if err := helper.Delete(creds.ServerURL); err != nil {
		t.Fatal(err)
	}
}

// TestWinCredHelperRetrieveAliases verifies that secrets can be accessed
// through variations on the URL
func TestWinCredHelperRetrieveAliases(t *testing.T) {
	tests := []struct {
		doc      string
		storeURL string
		readURL  string
	}{
		{
			doc:      "stored with port, retrieved without",
			storeURL: "https://foobar.docker.io:2376",
			readURL:  "https://foobar.docker.io",
		},
		{
			doc:      "stored as https, retrieved without scheme",
			storeURL: "https://foobar.docker.io",
			readURL:  "foobar.docker.io",
		},
		{
			doc:      "stored with path, retrieved without",
			storeURL: "https://foobar.docker.io/one/two",
			readURL:  "https://foobar.docker.io",
		},
	}

	helper := Wincred{}
	t.Cleanup(func() {
		for _, tc := range tests {
			if err := helper.Delete(tc.storeURL); err != nil && !credentials.IsErrCredentialsNotFound(err) {
				t.Errorf("cleanup: failed to delete '%s': %v", tc.storeURL, err)
			}
		}
	})

	// Clean store before testing.
	for _, tc := range tests {
		if err := helper.Delete(tc.storeURL); err != nil && !credentials.IsErrCredentialsNotFound(err) {
			t.Errorf("prepare: failed to delete '%s': %v", tc.storeURL, err)
		}
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.doc, func(t *testing.T) {
			c := &credentials.Credentials{ServerURL: tc.storeURL, Username: "hello", Secret: "world"}
			if err := helper.Add(c); err != nil {
				t.Fatalf("Error: failed to store secret for URL %q: %s", tc.storeURL, err)
			}
			if _, _, err := helper.Get(tc.readURL); err != nil {
				t.Errorf("Error: failed to read secret for URL %q using %q", tc.storeURL, tc.readURL)
			}
			if err := helper.Delete(tc.storeURL); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestWinCredHelperRetrieveStrict verifies that only matching secrets are
// returned.
func TestWinCredHelperRetrieveStrict(t *testing.T) {
	tests := []struct {
		doc      string
		storeURL string
		readURL  string
	}{
		{
			doc:      "stored as https, retrieved using http",
			storeURL: "https://foobar.docker.io:2376",
			readURL:  "http://foobar.docker.io:2376",
		},
		{
			doc:      "stored as http, retrieved using https",
			storeURL: "http://foobar.docker.io:2376",
			readURL:  "https://foobar.docker.io:2376",
		},
		{
			// stored as http, retrieved without a scheme specified (hence, using the default https://)
			doc:      "stored as http, retrieved without scheme",
			storeURL: "http://foobar.docker.io",
			readURL:  "foobar.docker.io:5678",
		},
		{
			doc:      "non-matching ports",
			storeURL: "https://foobar.docker.io:1234",
			readURL:  "https://foobar.docker.io:5678",
		},
		// TODO: is this desired behavior? The other way round does work
		// {
		// 	doc:      "non-matching ports (stored without port)",
		// 	storeURL: "https://foobar.docker.io",
		// 	readURL:  "https://foobar.docker.io:5678",
		// },
		{
			doc:      "non-matching paths",
			storeURL: "https://foobar.docker.io:1234/one/two",
			readURL:  "https://foobar.docker.io:1234/five/six",
		},
	}

	helper := Wincred{}
	t.Cleanup(func() {
		for _, tc := range tests {
			if err := helper.Delete(tc.storeURL); err != nil && !credentials.IsErrCredentialsNotFound(err) {
				t.Errorf("cleanup: failed to delete '%s': %v", tc.storeURL, err)
			}
		}
	})

	// Clean store before testing.
	for _, tc := range tests {
		if err := helper.Delete(tc.storeURL); err != nil && !credentials.IsErrCredentialsNotFound(err) {
			t.Errorf("prepare: failed to delete '%s': %v", tc.storeURL, err)
		}
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.doc, func(t *testing.T) {
			c := &credentials.Credentials{ServerURL: tc.storeURL, Username: "hello", Secret: "world"}
			if err := helper.Add(c); err != nil {
				t.Fatalf("Error: failed to store secret for URL %q: %s", tc.storeURL, err)
			}
			if _, _, err := helper.Get(tc.readURL); err == nil {
				t.Errorf("Error: managed to read secret for URL %q using %q, but should not be able to", tc.storeURL, tc.readURL)
			}
			if err := helper.Delete(tc.storeURL); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestWinCredHelperStoreRetrieve verifies that secrets stored in the
// the keychain can be read back using the URL that was used to store them.
func TestWinCredHelperStoreRetrieve(t *testing.T) {
	tests := []struct {
		url string
	}{
		{url: "foobar.docker.io"},
		{url: "foobar.docker.io:2376"},
		{url: "//foobar.docker.io:2376"},
		{url: "https://foobar.docker.io:2376"},
		{url: "http://foobar.docker.io:2376"},
		{url: "https://foobar.docker.io:2376/some/path"},
		{url: "https://foobar.docker.io:2376/some/other/path"},
		{url: "https://foobar.docker.io:2376/some/other/path?foo=bar"},
	}

	helper := Wincred{}
	t.Cleanup(func() {
		for _, tc := range tests {
			if err := helper.Delete(tc.url); err != nil && !credentials.IsErrCredentialsNotFound(err) {
				t.Errorf("cleanup: failed to delete '%s': %v", tc.url, err)
			}
		}
	})

	// Clean store before testing.
	for _, tc := range tests {
		if err := helper.Delete(tc.url); err != nil && !credentials.IsErrCredentialsNotFound(err) {
			t.Errorf("prepare: failed to delete '%s': %v", tc.url, err)
		}
	}

	// Note that we don't delete between individual tests here, to verify that
	// subsequent stores/overwrites don't affect storing / retrieving secrets.
	for i, tc := range tests {
		tc := tc
		t.Run(tc.url, func(t *testing.T) {
			c := &credentials.Credentials{
				ServerURL: tc.url,
				Username:  fmt.Sprintf("user-%d", i),
				Secret:    fmt.Sprintf("secret-%d", i),
			}

			if err := helper.Add(c); err != nil {
				t.Fatalf("Error: failed to store secret for URL: %s: %s", tc.url, err)
			}
			user, secret, err := helper.Get(tc.url)
			if err != nil {
				t.Fatalf("Error: failed to read secret for URL %q: %s", tc.url, err)
			}
			if user != c.Username {
				t.Errorf("Error: expected username %s, got username %s for URL: %s", c.Username, user, tc.url)
			}
			if secret != c.Secret {
				t.Errorf("Error: expected secret %s, got secret %s for URL: %s", c.Secret, secret, tc.url)
			}
		})
	}
}

func TestMissingCredentials(t *testing.T) {
	helper := Wincred{}
	_, _, err := helper.Get("https://adsfasdf.wrewerwer.com/asdfsdddd")
	if !credentials.IsErrCredentialsNotFound(err) {
		t.Fatalf("expected ErrCredentialsNotFound, got %v", err)
	}
}

func chunkCredentials(t *testing.T, serverURL string) []*winc.GenericCredential {
	t.Helper()
	var chunks []*winc.GenericCredential
	for index := 0; ; index++ {
		c, err := winc.GetGenericCredential(chunkTarget(serverURL, index))
		if err != nil {
			if errors.Is(err, winc.ErrElementNotFound) {
				return chunks
			}
			t.Fatalf("failed to read chunk %d: %v", index, err)
		}
		chunks = append(chunks, c)
	}
}

func chunkCount(g *winc.GenericCredential) string {
	value, _ := attribute(g, chunkCountKey)
	return string(value)
}

func deleteOnCleanup(t *testing.T, serverURL string) {
	t.Helper()
	t.Cleanup(func() {
		if err := (Wincred{}).Delete(serverURL); err != nil {
			t.Errorf("cleanup: failed to delete %q: %v", serverURL, err)
		}
	})
}

func TestWinCredHelperLargeSecret(t *testing.T) {
	tests := []struct {
		doc    string
		size   int
		chunks int
	}{
		{doc: "secret exactly filling the credential blob", size: maxCredentialBlobSize, chunks: 0},
		{doc: "one byte over the credential blob", size: maxCredentialBlobSize + 1, chunks: 2},
		{doc: "secret exactly filling two chunks", size: 2 * maxCredentialBlobSize, chunks: 2},
		{doc: "secret spilling into a ninth chunk", size: 8*maxCredentialBlobSize + 17, chunks: 9},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			helper := Wincred{}
			const serverURL = "https://large-secret.docker.io"
			c := &credentials.Credentials{
				ServerURL: serverURL,
				Username:  "large",
				Secret:    string(testSecret(tc.size)),
			}
			deleteOnCleanup(t, serverURL)

			if err := helper.Add(c); err != nil {
				t.Fatalf("failed to store a %d byte secret: %v", tc.size, err)
			}

			g, err := winc.GetGenericCredential(serverURL)
			if err != nil {
				t.Fatalf("failed to read the raw credential: %v", err)
			}
			if chunks := len(chunkCredentials(t, serverURL)); chunks != tc.chunks {
				t.Errorf("stored %d chunk credentials, expected %d", chunks, tc.chunks)
			}
			if tc.chunks == 0 {
				if len(g.CredentialBlob) != tc.size {
					t.Errorf("credential blob is %d bytes, expected %d", len(g.CredentialBlob), tc.size)
				}
				if count := chunkCount(g); count != "" {
					t.Errorf("unexpected chunk count %q", count)
				}
			} else {
				if len(g.CredentialBlob) != 0 {
					t.Errorf("credential blob is %d bytes, expected it to be empty for a chunked secret", len(g.CredentialBlob))
				}
				if count, want := chunkCount(g), strconv.Itoa(tc.chunks); count != want {
					t.Errorf("chunk count is %q, expected %q", count, want)
				}
			}

			username, secret, err := helper.Get(serverURL)
			if err != nil {
				t.Fatalf("failed to read a %d byte secret: %v", tc.size, err)
			}
			if username != c.Username {
				t.Errorf("expected username %q, got %q", c.Username, username)
			}
			if secret != c.Secret {
				t.Errorf("round-tripped secret is %d bytes, expected %d", len(secret), len(c.Secret))
			}

			auths, err := helper.List()
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := auths[serverURL]; !ok {
				t.Errorf("stored credential %q is not listed", serverURL)
			}
			for target := range auths {
				if strings.HasPrefix(target, serverURL+":chunk:") {
					t.Errorf("chunk credential %q is listed", target)
				}
			}

			if err := helper.Delete(serverURL); err != nil {
				t.Fatalf("failed to delete credentials: %v", err)
			}
			if _, _, err := helper.Get(serverURL); !credentials.IsErrCredentialsNotFound(err) {
				t.Fatalf("expected ErrCredentialsNotFound after delete, got %v", err)
			}
			if chunks := len(chunkCredentials(t, serverURL)); chunks != 0 {
				t.Errorf("%d chunk credentials left after delete", chunks)
			}
		})
	}
}

func TestWinCredHelperReplaceLargeSecret(t *testing.T) {
	tests := []struct {
		doc    string
		size   int
		chunks int
	}{
		{doc: "with a secret that fits in the credential blob", size: 12, chunks: 0},
		{doc: "with a secret of fewer chunks", size: maxCredentialBlobSize + 1, chunks: 2},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			helper := Wincred{}
			const serverURL = "https://replace-secret.docker.io"
			deleteOnCleanup(t, serverURL)

			large := &credentials.Credentials{
				ServerURL: serverURL,
				Username:  "large",
				Secret:    string(testSecret(4 * maxCredentialBlobSize)),
			}
			if err := helper.Add(large); err != nil {
				t.Fatalf("failed to store a large secret: %v", err)
			}

			replacement := &credentials.Credentials{
				ServerURL: serverURL,
				Username:  "replacement",
				Secret:    string(testSecret(tc.size)),
			}
			if err := helper.Add(replacement); err != nil {
				t.Fatalf("failed to replace the large secret: %v", err)
			}

			if chunks := len(chunkCredentials(t, serverURL)); chunks != tc.chunks {
				t.Errorf("found %d chunk credentials, expected %d", chunks, tc.chunks)
			}
			username, secret, err := helper.Get(serverURL)
			if err != nil {
				t.Fatalf("failed to read the replaced secret: %v", err)
			}
			if username != replacement.Username || secret != replacement.Secret {
				t.Errorf("expected replaced credentials %q/%d bytes, got %q/%d bytes", replacement.Username, len(replacement.Secret), username, len(secret))
			}
		})
	}
}

func TestWinCredHelperMissingChunk(t *testing.T) {
	helper := Wincred{}
	const serverURL = "https://missing-chunk.docker.io"
	deleteOnCleanup(t, serverURL)

	c := &credentials.Credentials{
		ServerURL: serverURL,
		Username:  "large",
		Secret:    string(testSecret(3 * maxCredentialBlobSize)),
	}
	if err := helper.Add(c); err != nil {
		t.Fatalf("failed to store a large secret: %v", err)
	}
	if err := winc.NewGenericCredential(chunkTarget(serverURL, 2)).Delete(); err != nil {
		t.Fatalf("failed to delete the last chunk: %v", err)
	}

	if _, secret, err := helper.Get(serverURL); err == nil {
		t.Fatalf("expected an error for a missing chunk, got a %d byte secret", len(secret))
	}
}

func TestWinCredHelperInterruptedReplace(t *testing.T) {
	helper := Wincred{}
	const serverURL = "https://interrupted-replace.docker.io"
	deleteOnCleanup(t, serverURL)

	c := &credentials.Credentials{
		ServerURL: serverURL,
		Username:  "large",
		Secret:    string(testSecret(2 * maxCredentialBlobSize)),
	}
	if err := helper.Add(c); err != nil {
		t.Fatalf("failed to store a large secret: %v", err)
	}

	if err := removeChunked(serverURL); err != nil {
		t.Fatalf("failed to remove the chunked secret: %v", err)
	}
	if _, _, err := helper.Get(serverURL); !credentials.IsErrCredentialsNotFound(err) {
		t.Fatalf("expected ErrCredentialsNotFound, got %v", err)
	}
	if chunks := len(chunkCredentials(t, serverURL)); chunks != 0 {
		t.Errorf("%d chunk credentials left", chunks)
	}
}
