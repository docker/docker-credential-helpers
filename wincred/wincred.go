//go:build windows

package wincred

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	winc "github.com/danieljoos/wincred"
	"github.com/docker/docker-credential-helpers/credentials"
	"github.com/docker/docker-credential-helpers/registryurl"
)

// chunkIndexKey marks a credential as a chunk of another credential's secret.
const chunkIndexKey = "chunk:index"

// Wincred handles secrets using the Windows credential service.
type Wincred struct{}

// Add adds new credentials to the windows credentials manager.
//
// A secret larger than a credential blob is stored in chunk credentials. The
// server's credential then keeps an empty blob, so that older helpers read an
// empty secret, never a truncated one.
func (h Wincred) Add(creds *credentials.Credentials) error {
	if err := removeChunked(creds.ServerURL); err != nil {
		return err
	}

	g := winc.NewGenericCredential(creds.ServerURL)
	g.UserName = creds.Username
	g.Persist = winc.PersistLocalMachine
	g.Attributes = append(g.Attributes, winc.CredentialAttribute{
		Keyword: "label",
		Value:   []byte(credentials.CredsLabel),
	})

	secret := []byte(creds.Secret)
	if len(secret) <= maxCredentialBlobSize {
		g.CredentialBlob = secret
		return g.Write()
	}

	chunks := chunkSecret(secret)
	for index, chunk := range chunks {
		// No label: hides chunks from List and Get, in older helpers too.
		c := winc.NewGenericCredential(chunkTarget(creds.ServerURL, index))
		c.UserName = creds.Username
		c.CredentialBlob = chunk
		c.Persist = winc.PersistLocalMachine
		c.Attributes = append(c.Attributes, winc.CredentialAttribute{
			Keyword: chunkIndexKey,
			Value:   []byte(strconv.Itoa(index)),
		})
		if err := c.Write(); err != nil {
			return err
		}
	}
	g.Attributes = append(g.Attributes, winc.CredentialAttribute{
		Keyword: chunkCountKey,
		Value:   []byte(strconv.Itoa(len(chunks))),
	})
	return g.Write()
}

// Delete removes credentials from the windows credentials manager.
func (h Wincred) Delete(serverURL string) error {
	g, err := winc.GetGenericCredential(serverURL)
	if g == nil {
		return nil
	}
	if err != nil {
		return err
	}
	// Credential first, so a failure cannot leave it referring to missing
	// chunks.
	if err := g.Delete(); err != nil {
		return err
	}
	return deleteChunks(serverURL)
}

// Get retrieves credentials from the windows credentials manager.
func (h Wincred) Get(serverURL string) (string, string, error) {
	target, err := getTarget(serverURL)
	if err != nil {
		return "", "", err
	} else if target == "" {
		return "", "", credentials.NewErrCredentialsNotFound()
	}

	g, _ := winc.GetGenericCredential(target)
	if g == nil {
		return "", "", credentials.NewErrCredentialsNotFound()
	}

	for _, attr := range g.Attributes {
		if attr.Keyword == "label" && bytes.Equal(attr.Value, []byte(credentials.CredsLabel)) {
			secret, err := readSecret(g)
			if err != nil {
				return "", "", err
			}
			return g.UserName, string(secret), nil
		}
	}
	return "", "", credentials.NewErrCredentialsNotFound()
}

func readSecret(g *winc.GenericCredential) ([]byte, error) {
	value, chunked := attribute(g, chunkCountKey)
	if !chunked {
		return g.CredentialBlob, nil
	}
	count, err := parseChunkCount(value)
	if err != nil {
		return nil, err
	}
	var secret []byte
	for index := 0; index < count; index++ {
		c, err := winc.GetGenericCredential(chunkTarget(g.TargetName, index))
		if err != nil {
			return nil, fmt.Errorf("reading secret chunk %d of %d: %w", index+1, count, err)
		}
		if _, ok := attribute(c, chunkIndexKey); !ok {
			return nil, fmt.Errorf("credential %q is not a secret chunk", c.TargetName)
		}
		secret = append(secret, c.CredentialBlob...)
	}
	return secret, nil
}

// removeChunked removes target's chunks, and target itself if it refers to
// chunks: a stale chunk count read against new chunks would yield part of the
// new secret if Add were interrupted.
func removeChunked(target string) error {
	g, err := winc.GetGenericCredential(target)
	if err != nil && !errors.Is(err, winc.ErrElementNotFound) {
		return err
	}
	if g != nil {
		if _, chunked := attribute(g, chunkCountKey); chunked {
			if err := g.Delete(); err != nil {
				return err
			}
		}
	}
	return deleteChunks(target)
}

func deleteChunks(target string) error {
	for index := 0; ; index++ {
		c, err := winc.GetGenericCredential(chunkTarget(target, index))
		if err != nil {
			if errors.Is(err, winc.ErrElementNotFound) {
				return nil
			}
			return err
		}
		// Not written by this helper.
		if _, ok := attribute(c, chunkIndexKey); !ok {
			return nil
		}
		if err := c.Delete(); err != nil {
			return err
		}
	}
}

func attribute(g *winc.GenericCredential, keyword string) ([]byte, bool) {
	for _, attr := range g.Attributes {
		if attr.Keyword == keyword {
			return attr.Value, true
		}
	}
	return nil, false
}

func getTarget(serverURL string) (string, error) {
	s, err := registryurl.Parse(serverURL)
	if err != nil {
		return serverURL, nil
	}

	creds, err := winc.List()
	if err != nil {
		return "", err
	}

	var targets []string
	for _, cred := range creds {
		for _, attr := range cred.Attributes {
			if attr.Keyword == "label" && bytes.Equal(attr.Value, []byte(credentials.CredsLabel)) {
				targets = append(targets, cred.TargetName)
			}
		}
	}

	if target, found := findMatch(s, targets, exactMatch); found {
		return target, nil
	}

	if target, found := findMatch(s, targets, approximateMatch); found {
		return target, nil
	}

	return "", nil
}

func findMatch(serverUrl *url.URL, targets []string, matches func(url.URL, url.URL) bool) (string, bool) {
	for _, target := range targets {
		tURL, err := registryurl.Parse(target)
		if err != nil {
			continue
		}
		if matches(*serverUrl, *tURL) {
			return target, true
		}
	}
	return "", false
}

func exactMatch(serverURL, target url.URL) bool {
	return serverURL.String() == target.String()
}

func approximateMatch(serverURL, target url.URL) bool {
	// if scheme is missing assume it is the same as target
	if serverURL.Scheme == "" {
		serverURL.Scheme = target.Scheme
	}
	// if port is missing assume it is the same as target
	if serverURL.Port() == "" && target.Port() != "" {
		serverURL.Host = serverURL.Host + ":" + target.Port()
	}
	// if path is missing assume it is the same as target
	if serverURL.Path == "" {
		serverURL.Path = target.Path
	}
	return serverURL.String() == target.String()
}

// List returns the stored URLs and corresponding usernames for a given credentials label.
func (h Wincred) List() (map[string]string, error) {
	creds, err := winc.List()
	if err != nil {
		return nil, err
	}

	resp := make(map[string]string)

	for _, cred := range creds {
		for _, attr := range cred.Attributes {
			if attr.Keyword == "label" && bytes.Equal(attr.Value, []byte(credentials.CredsLabel)) {
				resp[cred.TargetName] = cred.UserName
				break
			}
		}
	}

	return resp, nil
}
