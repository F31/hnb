package iam

import (
	"crypto/sha256"
	"encoding/hex"
)

func hexDecodeForTest(value string) ([]byte, error) { return hex.DecodeString(value) }
func encodeHexForTest(value []byte) string          { return hex.EncodeToString(value) }
func sha256Sum(value []byte) []byte                 { sum := sha256.Sum256(value); return sum[:] }
