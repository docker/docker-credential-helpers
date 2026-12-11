package wincred

import (
	"fmt"
	"strconv"
)

const (
	// maxCredentialBlobSize is CRED_MAX_CREDENTIAL_BLOB_SIZE.
	maxCredentialBlobSize = 5 * 512

	// chunkCountKey marks a credential whose secret is stored in chunk
	// credentials.
	chunkCountKey = "chunk:count"
)

func chunkSecret(secret []byte) [][]byte {
	chunks := make([][]byte, 0, (len(secret)+maxCredentialBlobSize-1)/maxCredentialBlobSize)
	for len(secret) > 0 {
		n := min(maxCredentialBlobSize, len(secret))
		chunks = append(chunks, secret[:n])
		secret = secret[n:]
	}
	return chunks
}

// chunkTarget returns the target name of a chunk of target's secret.
func chunkTarget(target string, index int) string {
	return target + ":chunk:" + strconv.Itoa(index)
}

func parseChunkCount(value []byte) (int, error) {
	count, err := strconv.Atoi(string(value))
	if err != nil || count < 1 {
		return 0, fmt.Errorf("credential has an invalid %s attribute %q", chunkCountKey, value)
	}
	return count, nil
}
