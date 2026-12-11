package wincred

import (
	"bytes"
	"testing"
)

func testSecret(size int) []byte {
	secret := make([]byte, size)
	for i := range secret {
		secret[i] = byte('!' + (i*7)%90)
	}
	return secret
}

func TestChunkSecret(t *testing.T) {
	tests := []struct {
		doc    string
		size   int
		chunks int
	}{
		{doc: "empty secret", size: 0, chunks: 0},
		{doc: "short secret", size: 42, chunks: 1},
		{doc: "secret exactly filling a credential blob", size: maxCredentialBlobSize, chunks: 1},
		{doc: "one byte over a credential blob", size: maxCredentialBlobSize + 1, chunks: 2},
		{doc: "secret exactly filling two credential blobs", size: 2 * maxCredentialBlobSize, chunks: 2},
		{doc: "secret spilling into a ninth credential blob", size: 8*maxCredentialBlobSize + 17, chunks: 9},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			secret := testSecret(tc.size)
			chunks := chunkSecret(secret)
			if len(chunks) != tc.chunks {
				t.Fatalf("got %d chunks, expected %d", len(chunks), tc.chunks)
			}
			for i, chunk := range chunks {
				if len(chunk) == 0 || len(chunk) > maxCredentialBlobSize {
					t.Errorf("chunk %d is %d bytes, expected 1 to %d", i, len(chunk), maxCredentialBlobSize)
				}
			}
			if !bytes.Equal(bytes.Join(chunks, nil), secret) {
				t.Error("chunks do not reconstruct the original secret")
			}
		})
	}
}

func TestChunkTarget(t *testing.T) {
	const target = "https://foobar.docker.io:2376/v1"
	if got, want := chunkTarget(target, 3), target+":chunk:3"; got != want {
		t.Errorf("got %q, expected %q", got, want)
	}
}

func TestParseChunkCount(t *testing.T) {
	tests := []struct {
		doc     string
		value   string
		count   int
		wantErr bool
	}{
		{doc: "single chunk", value: "1", count: 1},
		{doc: "multiple chunks", value: "12", count: 12},
		{doc: "zero", value: "0", wantErr: true},
		{doc: "negative", value: "-1", wantErr: true},
		{doc: "not a number", value: "two", wantErr: true},
		{doc: "empty", value: "", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.doc, func(t *testing.T) {
			count, err := parseChunkCount([]byte(tc.value))
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected an error, got none")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if count != tc.count {
				t.Errorf("got %d, expected %d", count, tc.count)
			}
		})
	}
}
