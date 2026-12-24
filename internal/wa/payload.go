package wa

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

var errKeyLength = errors.New("invalid key length")

const (
	MethodWAOld = "wa_old"
	MethodSMS   = "sms"
	MethodVoice = "voice"
	MethodFlash = "flash"
)

func ValidMethod(method string) bool {
	switch method {
	case MethodWAOld, MethodSMS, MethodVoice, MethodFlash:
		return true
	default:
		return false
	}
}

var b64 = base64.RawURLEncoding

func base64URL(b []byte) string { return b64.EncodeToString(b) }

func randInt(max int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

func BuildUserAgent(version string) (string, error) {
	iosIdx, err := randInt(len(IOSVersions))
	if err != nil {
		return "", err
	}
	modelIdx, err := randInt(len(DeviceModels))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("WhatsApp/%s iOS/%s Device/%s",
		version, IOSVersions[iosIdx], DeviceModels[modelIdx]), nil
}

func BuildToken(version, salt, phoneNumber string) string {
	versionHash := md5.Sum([]byte(version))
	h := md5.Sum([]byte(salt + hex.EncodeToString(versionHash[:]) + phoneNumber))
	return hex.EncodeToString(h[:])
}

func encodeRegistrationID(id uint32) []byte {
	out := make([]byte, 4)
	binary.BigEndian.PutUint32(out, id)
	return out
}

// BuildRegistrationPayload produces the query params for /v2/code.
func BuildRegistrationPayload(version, salt, countryCode, phoneNumber, method string) (map[string]string, error) {
	if !ValidMethod(method) {
		return nil, fmt.Errorf("unsupported otp method %q", method)
	}
	noiseKeyPair, err := RandomKeyPair()
	if err != nil {
		return nil, err
	}
	identityKeyPair, err := RandomKeyPair()
	if err != nil {
		return nil, err
	}
	preKey, err := NewSignedPreKey(identityKeyPair)
	if err != nil {
		return nil, err
	}

	regID, err := randInt(16384)
	if err != nil {
		return nil, err
	}
	expID, err := randomBytes(16)
	if err != nil {
		return nil, err
	}
	reqID, err := randomBytes(20)
	if err != nil {
		return nil, err
	}
	fdid, err := randomUUID()
	if err != nil {
		return nil, err
	}
	pid, err := randInt(9000)
	if err != nil {
		return nil, err
	}

	return map[string]string{
		"cc":                 countryCode,
		"in":                 phoneNumber,
		"lg":                 "en",
		"lc":                 "GB",
		"mistyped":           "6",
		"authkey":            base64URL(noiseKeyPair.Public),
		"e_regid":            base64URL(encodeRegistrationID(uint32(regID))),
		"e_keytype":          "BQ",
		"e_ident":            base64URL(identityKeyPair.Public),
		"e_skey_id":          base64URL([]byte{0x00, 0x01, 0x00}),
		"e_skey_val":         base64URL(preKey.KeyPair.Public),
		"e_skey_sig":         base64URL(preKey.Signature),
		"fdid":               fdid,
		"expid":              base64URL(expID),
		"network_radio_type": "1",
		"simnum":             "1",
		"hasinrc":            "1",
		"pid":                strconv.Itoa(1000 + pid),
		"rc":                 "0",
		"id":                 base64URL(reqID),
		"token":              BuildToken(version, salt, phoneNumber),
		"method":             method,
	}, nil
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
