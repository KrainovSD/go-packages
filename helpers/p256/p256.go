package p256

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"hash"
	"io"
)

func NewKeys() (private []byte, public []byte, err error) {
	var curve = ecdh.P256()
	var privateKey *ecdh.PrivateKey
	if privateKey, err = curve.GenerateKey(rand.Reader); err != nil {
		return private, public, fmt.Errorf("gen private key: %w", err)
	}
	private = privateKey.Bytes()
	public = privateKey.PublicKey().Bytes()
	return private, public, nil
}

func NewPublic(private []byte) ([]byte, error) {
	var err error
	var curve = ecdh.P256()
	var key *ecdh.PrivateKey
	if key, err = curve.NewPrivateKey(private); err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	return key.PublicKey().Bytes(), nil
}

func BytesToString(content []byte) string {
	return base64.StdEncoding.EncodeToString(content)
}

func BytesFromString(content string) ([]byte, error) {
	var err error
	var raw []byte
	if raw, err = base64.StdEncoding.DecodeString(content); err != nil {
		return nil, fmt.Errorf("decode private key: %w", err)
	}
	return raw, nil
}

func Encrypt(content []byte, public []byte) ([]byte, error) {
	var err error
	var curve = ecdh.P256()
	var publicKey *ecdh.PublicKey
	if publicKey, err = curve.NewPublicKey(public); err != nil {
		return nil, fmt.Errorf("parse external public key: %w", err)
	}
	var ephemeralPrivateKey *ecdh.PrivateKey
	if ephemeralPrivateKey, err = curve.GenerateKey(rand.Reader); err != nil {
		return nil, fmt.Errorf("generate ephemeral key: %w", err)
	}
	var ephemeralPublicKey = ephemeralPrivateKey.PublicKey()
	var sharedSecret []byte
	if sharedSecret, err = ephemeralPrivateKey.ECDH(publicKey); err != nil {
		return nil, fmt.Errorf("get shared ECDH secret: %w", err)
	}
	var salt = make([]byte, 32)
	if _, err = rand.Read(salt); err != nil {
		return nil, fmt.Errorf("gen salt: %w", err)
	}
	var hkdfReader = hkdfNew(sha256.New, sharedSecret, salt, nil)
	var aesKey = make([]byte, 32)
	if _, err = io.ReadFull(hkdfReader, aesKey); err != nil {
		return nil, fmt.Errorf("gen aes key: %w", err)
	}
	var block cipher.Block
	if block, err = aes.NewCipher(aesKey); err != nil {
		return nil, fmt.Errorf("get new cipher block: %w", err)
	}
	var aesgcm cipher.AEAD
	if aesgcm, err = cipher.NewGCM(block); err != nil {
		return nil, fmt.Errorf("newGCM: %w", err)
	}
	var nonce = make([]byte, aesgcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("gen nonce: %w", err)
	}
	var cipherContent = aesgcm.Seal(nil, nonce, content, nil)
	var cipherInfo = make([]byte, 0, 65+32+12+len(cipherContent))
	cipherInfo = append(cipherInfo, ephemeralPublicKey.Bytes()...)
	cipherInfo = append(cipherInfo, salt...)
	cipherInfo = append(cipherInfo, nonce...)
	cipherInfo = append(cipherInfo, cipherContent...)
	return cipherInfo, nil
}

func Decrypt(content []byte, private []byte) ([]byte, error) {
	var err error
	var decrypted []byte
	if len(content) < 109 {
		return decrypted, fmt.Errorf("decrypt p256: content too short: %d bytes, expected at least 109", len(content))
	}
	var externalEphemeralPublicBytes = content[:65]
	var salt = content[65:97]
	var nonce = content[97:109]
	var encrypted = content[109:]
	var curve = ecdh.P256()
	var privateKey *ecdh.PrivateKey
	if privateKey, err = curve.NewPrivateKey(private); err != nil {
		return decrypted, fmt.Errorf("parse private key: %w", err)
	}
	var externalEphemeralPublicKey *ecdh.PublicKey
	if externalEphemeralPublicKey, err = curve.NewPublicKey(externalEphemeralPublicBytes); err != nil {
		return decrypted, fmt.Errorf("parse external ephemeral public key: %w", err)
	}
	var sharedSecret []byte
	if sharedSecret, err = privateKey.ECDH(externalEphemeralPublicKey); err != nil {
		return decrypted, fmt.Errorf("get shared secret: %w", err)
	}
	var hkdfReader = hkdfNew(sha256.New, sharedSecret, salt, nil)
	var aesKey = make([]byte, 32)
	if _, err = io.ReadFull(hkdfReader, aesKey); err != nil {
		return decrypted, fmt.Errorf("gen aes key: %w", err)
	}
	var block cipher.Block
	if block, err = aes.NewCipher(aesKey); err != nil {
		return decrypted, fmt.Errorf("get new cipher block: %w", err)
	}
	var aesgcm cipher.AEAD
	if aesgcm, err = cipher.NewGCM(block); err != nil {
		return decrypted, fmt.Errorf("newGCM: %w", err)
	}
	if decrypted, err = aesgcm.Open(nil, nonce, encrypted, nil); err != nil {
		return decrypted, fmt.Errorf("decode aes: %w", err)
	}
	return decrypted, nil
}

/** FROM OFFICIAL GO PACKAGE */
type hkdf struct {
	expander hash.Hash
	size     int

	info    []byte
	counter byte

	prev []byte
	buf  []byte
}

func (f *hkdf) Read(p []byte) (int, error) {
	need := len(p)
	remains := len(f.buf) + int(255-f.counter+1)*f.size
	if remains < need {
		return 0, errors.New("hkdf: entropy limit reached")
	}
	n := copy(p, f.buf)
	p = p[n:]

	for len(p) > 0 {
		if f.counter > 1 {
			f.expander.Reset()
		}
		f.expander.Write(f.prev)
		f.expander.Write(f.info)
		f.expander.Write([]byte{f.counter})
		f.prev = f.expander.Sum(f.prev[:0])
		f.counter++

		f.buf = f.prev
		n = copy(p, f.buf)
		p = p[n:]
	}
	f.buf = f.buf[n:]

	return need, nil
}

func extract(hash func() hash.Hash, secret, salt []byte) []byte {
	if salt == nil {
		salt = make([]byte, hash().Size())
	}
	extractor := hmac.New(hash, salt)
	extractor.Write(secret)
	return extractor.Sum(nil)
}

func expand(hash func() hash.Hash, pseudorandomKey, info []byte) io.Reader {
	expander := hmac.New(hash, pseudorandomKey)
	return &hkdf{expander, expander.Size(), info, 1, nil, nil}
}

func hkdfNew(hash func() hash.Hash, secret, salt, info []byte) io.Reader {
	prk := extract(hash, secret, salt)
	return expand(hash, prk, info)
}
