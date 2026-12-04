package main

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	mldsaContext       = "arza release binary"
	launcherSignatures = "ed25519+ml-dsa-87"
	ed25519SigSuffix   = ".sig"
	mldsaSigSuffix     = ".mldsa.sig"
)

var (
	ReleasePublicKeyBase64      = ""
	ReleaseMLDSAPublicKeyBase64 = ""
)

type Signatures struct {
	Ed25519 []byte
	MLDSA   []byte
}

type ReleaseKeys struct {
	Ed25519 ed25519.PublicKey
	MLDSA   *mldsa.PublicKey
}

type SigningKeys struct {
	Ed25519 ed25519.PrivateKey
	MLDSA   *mldsa.PrivateKey
}

func ParseReleaseKeys(edBase64, mldsaBase64 string) (*ReleaseKeys, error) {
	ed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(edBase64))
	if err != nil || len(ed) != ed25519.PublicKeySize {
		return nil, errors.New("this image has no Ed25519 release key")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(mldsaBase64))
	if err != nil || len(raw) == 0 {
		return nil, errors.New("this image has no ML-DSA release key")
	}
	pq, err := mldsa.NewPublicKey(mldsa.MLDSA87(), raw)
	if err != nil {
		return nil, fmt.Errorf("this image's ML-DSA release key: %w", err)
	}
	return &ReleaseKeys{Ed25519: ed25519.PublicKey(ed), MLDSA: pq}, nil
}

func (k *ReleaseKeys) Verify(data []byte, sigs Signatures) error {
	if k == nil {
		return errors.New("this image has no release keys")
	}
	digest := sha256.Sum256(data)
	if !ed25519.Verify(k.Ed25519, digest[:], sigs.Ed25519) {
		return errors.New("its Ed25519 signature doesn't match")
	}
	if len(sigs.MLDSA) == 0 {
		return errors.New("it has no ML-DSA signature")
	}
	if err := mldsa.Verify(k.MLDSA, data, sigs.MLDSA, &mldsa.Options{Context: mldsaContext}); err != nil {
		return errors.New("its ML-DSA signature doesn't match")
	}
	return nil
}

func ParseSigningKeys(edBase64, mldsaBase64 string) (*SigningKeys, error) {
	ed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(edBase64))
	if err != nil {
		return nil, fmt.Errorf("decode the Ed25519 signing key: %w", err)
	}
	var edKey ed25519.PrivateKey
	switch len(ed) {
	case ed25519.SeedSize:
		edKey = ed25519.NewKeyFromSeed(ed)
	case ed25519.PrivateKeySize:
		edKey = ed25519.PrivateKey(ed)
	default:
		return nil, fmt.Errorf("the Ed25519 signing key must be a %d-byte seed or a %d-byte private key, got %d bytes", ed25519.SeedSize, ed25519.PrivateKeySize, len(ed))
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(mldsaBase64))
	if err != nil {
		return nil, fmt.Errorf("decode the ML-DSA signing key: %w", err)
	}
	pq, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed)
	if err != nil {
		return nil, fmt.Errorf("the ML-DSA signing key: %w", err)
	}
	return &SigningKeys{Ed25519: edKey, MLDSA: pq}, nil
}

func (k *SigningKeys) Public() *ReleaseKeys {
	return &ReleaseKeys{Ed25519: k.Ed25519.Public().(ed25519.PublicKey), MLDSA: k.MLDSA.PublicKey()}
}

func (k *SigningKeys) Sign(data []byte) (Signatures, error) {
	digest := sha256.Sum256(data)
	pq, err := k.MLDSA.Sign(nil, data, &mldsa.Options{Context: mldsaContext})
	if err != nil {
		return Signatures{}, err
	}
	return Signatures{Ed25519: ed25519.Sign(k.Ed25519, digest[:]), MLDSA: pq}, nil
}

func signingKeysFromEnv() (*SigningKeys, error) {
	ed := os.Getenv("RELEASE_SIGNING_KEY")
	pq := os.Getenv("RELEASE_MLDSA_SIGNING_KEY")
	if strings.TrimSpace(ed) == "" {
		return nil, errors.New("RELEASE_SIGNING_KEY is required")
	}
	if strings.TrimSpace(pq) == "" {
		return nil, errors.New("RELEASE_MLDSA_SIGNING_KEY is required")
	}
	return ParseSigningKeys(ed, pq)
}

func runSign(paths []string) error {
	if len(paths) == 0 {
		return errors.New("usage: arza-launcher sign FILE [FILE...]")
	}
	keys, err := signingKeysFromEnv()
	if err != nil {
		return err
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sigs, err := keys.Sign(data)
		if err != nil {
			return err
		}
		if err := os.WriteFile(p+ed25519SigSuffix, sigs.Ed25519, 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(p+mldsaSigSuffix, sigs.MLDSA, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func readSignatures(path string) (Signatures, error) {
	pq, err := os.ReadFile(path + mldsaSigSuffix)
	if errors.Is(err, os.ErrNotExist) {
		return Signatures{}, errors.New("it has no ML-DSA signature")
	}
	if err != nil {
		return Signatures{}, err
	}
	ed, err := os.ReadFile(path + ed25519SigSuffix)
	if errors.Is(err, os.ErrNotExist) {
		return Signatures{}, errors.New("it has no Ed25519 signature")
	}
	if err != nil {
		return Signatures{}, err
	}
	return Signatures{Ed25519: ed, MLDSA: pq}, nil
}

func verifyFile(keys *ReleaseKeys, path string) error {
	if keys == nil {
		return errors.New("this image has no release keys")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sigs, err := readSignatures(path)
	if err != nil {
		return err
	}
	return keys.Verify(data, sigs)
}

func runVerify(paths []string) error {
	if len(paths) == 0 {
		return errors.New("usage: arza-launcher verify FILE [FILE...]")
	}
	keys, err := ParseReleaseKeys(ReleasePublicKeyBase64, ReleaseMLDSAPublicKeyBase64)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := verifyFile(keys, p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		fmt.Printf("%s: both signatures match\n", p)
	}
	return nil
}

func runKeygen(args []string, out io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: arza-launcher keygen ed25519|ml-dsa-87 FILE")
	}
	var private, public []byte
	switch args[0] {
	case "ed25519":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		private, public = priv.Seed(), pub
	case "ml-dsa-87":
		priv, err := mldsa.GenerateKey(mldsa.MLDSA87())
		if err != nil {
			return err
		}
		private, public = priv.Bytes(), priv.PublicKey().Bytes()
	default:
		return fmt.Errorf("unknown kind of key %q: ed25519 or ml-dsa-87", args[0])
	}
	f, err := os.OpenFile(args[1], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(private) + "\n"); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, base64.StdEncoding.EncodeToString(public))
	return err
}
