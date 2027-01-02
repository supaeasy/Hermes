package omnibus

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
)

// MetronCoverHashAlgorithm identifies the hash format documented by Metron:
// Python ImageHash phash with the default 8x8 hash size (64 bits, 16 hex
// characters). Hermes' native visual fingerprint is intentionally not treated
// as this format.
const MetronCoverHashAlgorithm = "imagehash-phash-8x8-v1"

var ErrInvalidCoverHash = errors.New("invalid cover hash")

// CoverHashReferenceProvider is the optional hash-only provider seam. An
// implementation may use Metron or another administrator-approved source, but
// Hermes does not ship an active network client and remains offline-first.
type CoverHashReferenceProvider interface {
	SearchByCoverHash(context.Context, string, int) ([]CoverHashReference, error)
}

// NormalizeCoverHash validates and canonicalizes a provider hash without
// contacting a provider or decoding artwork. Keeping this strict prevents a
// dHash/native fingerprint from being sent to a cover_hash_near endpoint.
func NormalizeCoverHash(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) != 16 {
		return "", ErrInvalidCoverHash
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", ErrInvalidCoverHash
	}
	return value, nil
}

// CoverHashDistance returns ImageHash's Hamming distance. It is deliberately
// a comparison primitive only; Hermes does not generate a provider hash here,
// so exact Python ImageHash resampling/DCT compatibility remains explicit.
func CoverHashDistance(left, right string) (int, error) {
	a, err := NormalizeCoverHash(left)
	if err != nil {
		return 0, err
	}
	b, err := NormalizeCoverHash(right)
	if err != nil {
		return 0, err
	}
	leftBytes, _ := hex.DecodeString(a)
	rightBytes, _ := hex.DecodeString(b)
	distance := 0
	for i := range leftBytes {
		distance += bitCount8(leftBytes[i] ^ rightBytes[i])
	}
	return distance, nil
}

func bitCount8(value byte) int {
	count := 0
	for value != 0 {
		value &= value - 1
		count++
	}
	return count
}

// CoverHashReference is a hash-only, offline reference. It may point to a
// standalone local issue or a provider manifest, but it never contains image
// bytes. Verified must be set only by an existing canonical mapping; review
// proposals and omnibus-derived identities are intentionally excluded.
type CoverHashReference struct {
	CanonicalIssueID string                    `json:"canonicalIssueId"`
	GCDID            string                    `json:"gcdId,omitempty"`
	VariantOfID      string                    `json:"variantOfId,omitempty"`
	SourceBookID     string                    `json:"sourceBookId,omitempty"`
	ArchiveSHA256    string                    `json:"archiveSha256,omitempty"`
	CoverHash        string                    `json:"coverHash"`
	Algorithm        string                    `json:"algorithm"`
	Fingerprint      ReferenceCoverFingerprint `json:"fingerprint,omitempty"`
	Source           string                    `json:"source"`
	Verified         bool                      `json:"verified"`
}
