package vyfi

import (
	"encoding/hex"
	"errors"
	"strings"
)

// paymentCredential is the payment part (hex) of a Shelley address written
// in bech32 (addr1…): bytes 1 to 28 after the header byte.
func paymentCredential(address string) (string, error) {
	const charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
	sep := strings.LastIndexByte(address, '1')
	if sep < 1 || len(address)-sep < 8 {
		return "", errors.New("not a bech32 address")
	}
	data := address[sep+1 : len(address)-6] // without the 6-character checksum
	var bytes []byte
	acc, bits := 0, 0
	for _, c := range data {
		v := strings.IndexRune(charset, c)
		if v < 0 {
			return "", errors.New("not a bech32 address")
		}
		acc, bits = acc<<5|v, bits+5
		for bits >= 8 {
			bits -= 8
			bytes = append(bytes, byte(acc>>bits))
			acc &= 1<<bits - 1
		}
	}
	if len(bytes) < 29 {
		return "", errors.New("address too short")
	}
	return hex.EncodeToString(bytes[1:29]), nil
}
