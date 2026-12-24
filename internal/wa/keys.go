package wa

import (
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"

	"filippo.io/edwards25519"
	"golang.org/x/crypto/curve25519"
)

const (
	keyLength       = 32
	signatureLength = 64
)

// KeyPair holds a clamped X25519 private key and its Montgomery public key.
type KeyPair struct {
	Public  []byte
	Private []byte
}

func clampScalar(seed []byte) []byte {
	sk := make([]byte, keyLength)
	copy(sk, seed)
	sk[0] &= 248
	sk[31] &= 127
	sk[31] |= 64
	return sk
}

func KeyPairFromSeed(seed []byte) (KeyPair, error) {
	if len(seed) != keyLength {
		return KeyPair{}, errKeyLength
	}
	sk := clampScalar(seed)
	pk, err := curve25519.X25519(sk, curve25519.Basepoint)
	if err != nil {
		return KeyPair{}, err
	}
	pk[31] &= 127
	return KeyPair{Public: pk, Private: sk}, nil
}

func RandomKeyPair() (KeyPair, error) {
	seed := make([]byte, keyLength)
	if _, err := rand.Read(seed); err != nil {
		return KeyPair{}, err
	}
	return KeyPairFromSeed(seed)
}

// Sign reproduces the Signal/WhatsApp variant (noble implementation in
// ../phicare/core/protocol/keys.ts): Ed25519-shaped signature over a clamped
// X25519 private key, with the sign bit folded into the last signature byte.
func Sign(privateKey, message []byte) ([]byte, error) {
	if len(privateKey) != keyLength {
		return nil, errKeyLength
	}
	sk := clampScalar(privateKey)

	scalar, err := edwards25519.NewScalar().SetBytesWithClamping(sk)
	if err != nil {
		return nil, err
	}
	edPublic := edwards25519.NewIdentityPoint().ScalarBaseMult(scalar).Bytes()
	signBit := edPublic[31] & 0x80

	rInput := make([]byte, 0, len(sk)+len(message))
	rInput = append(rInput, sk...)
	rInput = append(rInput, message...)
	rDigest := sha512.Sum512(rInput)
	r, err := edwards25519.NewScalar().SetUniformBytes(rDigest[:])
	if err != nil {
		return nil, err
	}
	rEncoded := edwards25519.NewIdentityPoint().ScalarBaseMult(r).Bytes()

	hInput := make([]byte, 0, len(rEncoded)+len(edPublic)+len(message))
	hInput = append(hInput, rEncoded...)
	hInput = append(hInput, edPublic...)
	hInput = append(hInput, message...)
	hDigest := sha512.Sum512(hInput)
	h, err := edwards25519.NewScalar().SetUniformBytes(hDigest[:])
	if err != nil {
		return nil, err
	}

	s := edwards25519.NewScalar().Multiply(h, scalar)
	s.Add(s, r)

	sig := make([]byte, signatureLength)
	copy(sig[0:32], rEncoded)
	copy(sig[32:64], s.Bytes())
	sig[63] |= signBit
	return sig, nil
}

func prefixedPublicKey(publicKey []byte) []byte {
	if len(publicKey) == 33 {
		return publicKey
	}
	out := make([]byte, 33)
	out[0] = 0x05
	copy(out[1:], publicKey)
	return out
}

// SignedPreKey mirrors signedPreKey() in ../phicare.
type SignedPreKey struct {
	KeyPair   KeyPair
	Signature []byte
}

func NewSignedPreKey(identity KeyPair) (SignedPreKey, error) {
	preKey, err := RandomKeyPair()
	if err != nil {
		return SignedPreKey{}, err
	}
	sig, err := Sign(identity.Private, prefixedPublicKey(preKey.Public))
	if err != nil {
		return SignedPreKey{}, err
	}
	return SignedPreKey{KeyPair: preKey, Signature: sig}, nil
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

func randomUUID() (string, error) {
	b, err := randomBytes(16)
	if err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	s := hex.EncodeToString(b)
	return s[0:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32], nil
}
