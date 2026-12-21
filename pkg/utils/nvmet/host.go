package nvmet

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"slices"
	"strings"

	"meoe.io/poly-csi/pkg/transport"
)

type Host struct {
	Nqn           string `json:"nqn"`
	NeedAuth      bool   `json:"need_auth"`
	HostKey       string `json:"host_key"`
	ControllerKey string `json:"controller_key"`
	HashType      string `json:"hash_type"`
	DhGroup       string `json:"dh_group"`
}

const (
	HashTypeHmacSha256 = "hmac(sha256)"
	HashTypeHmacSha384 = "hmac(sha384)"
	HashTypeHmacSha512 = "hmac(sha512)"

	DhGroupEmpty = "0"
	DhGroup2048  = "ffdhe2048"
	DhGroup3072  = "ffdhe3072"
	DhGroup4096  = "ffdhe4096"
	DhGroup6144  = "ffdhe6144"
	DhGroup8192  = "ffdhe8192"
)

func (c Host) Json() string {
	encoded, err := json.Marshal(c)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func (c Host) IsEqual(other Host) bool {
	if c.Nqn != other.Nqn {
		return false
	}
	if c.NeedAuth != other.NeedAuth {
		return false
	}
	if !c.NeedAuth && !other.NeedAuth {
		return true
	}
	// rest of the fields can be compared literally
	return c == other
}

func (c Host) Validate() error {
	if c.Nqn == "" {
		return fmt.Errorf("nqn is empty")
	}
	if c.Nqn != strings.TrimSpace(c.Nqn) {
		return fmt.Errorf("nqn has spaces")
	}
	if c.NeedAuth {
		if c.HostKey == "" {
			return fmt.Errorf("host_key is empty")
		}
		if c.HostKey != strings.TrimSpace(c.HostKey) {
			return fmt.Errorf("host_key has spaces")
		}
		if _, err := ParseKey(c.HostKey); err != nil {
			return fmt.Errorf("host_key is invalid: %w", err)
		}
		if c.ControllerKey == "" {
			return fmt.Errorf("controller_key is empty")
		}
		if c.ControllerKey != strings.TrimSpace(c.ControllerKey) {
			return fmt.Errorf("controller_key has spaces")
		}
		if _, err := ParseKey(c.ControllerKey); err != nil {
			return fmt.Errorf("controller_key is invalid: %w", err)
		}
		if c.HashType == "" {
			return fmt.Errorf("hash_type is empty")
		}
		if c.DhGroup == "" {
			return fmt.Errorf("dh_group is empty")
		}
	}
	return nil
}

type HashType struct {
	Name          string
	Code          string
	RequiredBytes []int
}

var (
	HashNone   = HashType{Name: "raw", Code: "00", RequiredBytes: []int{32, 48, 64}}
	HashSha256 = HashType{Name: "sha256", Code: "01", RequiredBytes: []int{32}}
	HashSha384 = HashType{Name: "sha384", Code: "02", RequiredBytes: []int{48}}
	HashSha512 = HashType{Name: "sha512", Code: "03", RequiredBytes: []int{64}}
)

func (ht HashType) CheckLength(keyLength int) bool {
	return slices.Contains(ht.RequiredBytes, keyLength)
}

type HostKey struct {
	Type string
	Hash HashType
	Key  []byte
}

func MakeHostKey(hashType HashType, key []byte) string {
	if !hashType.CheckLength(len(key)) {
		panic(fmt.Sprintf("hash %s needs %d bytes for key, but got %d", hashType.Name, hashType.RequiredBytes, len(key)))
	}

	checksum := crc32.ChecksumIEEE(key)
	checksumBytes := make([]byte, 4)
	binary.LittleEndian.PutUint32(checksumBytes, checksum)

	b64 := base64.RawStdEncoding.EncodeToString(append(key, checksumBytes...))
	return fmt.Sprintf("DHHC-1:%s:%s:", hashType.Code, b64)
}

func GenerateSha256(secret []byte, source string) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(source))
	key := h.Sum(nil)

	return MakeHostKey(HashSha256, key)
}

func GenerateSha512(secret []byte, source string) string {
	h := hmac.New(sha512.New, secret)
	h.Write([]byte(source))
	key := h.Sum(nil)

	return MakeHostKey(HashSha512, key)
}

func ParseKey(encoded string) (HostKey, error) {

	split := strings.Split(encoded, ":")
	if len(split) != 4 {
		return HostKey{}, fmt.Errorf("key must be in form DHHC-1:00:qwerty:")
	}

	prefix := split[0]
	hashTypeCode := split[1]
	keyB64 := split[2]
	empty := split[3]

	if prefix != "DHHC-1" {
		return HostKey{}, fmt.Errorf("key does not have 'DHHC-1' prefix")
	}
	var hashType HashType
	switch hashTypeCode {
	case "00":
		hashType = HashNone
	case "01":
		hashType = HashSha256
	case "02":
		hashType = HashSha384
	case "03":
		hashType = HashSha512
	default:
		return HostKey{}, fmt.Errorf("unknown hash type code '%s'", hashTypeCode)
	}

	keyWithCrc, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return HostKey{}, fmt.Errorf("decode key as base64: %w", err)
	}

	if len(keyWithCrc) < 5 {
		return HostKey{}, fmt.Errorf("key does not have crc")
	}
	key := keyWithCrc[:len(keyWithCrc)-4]

	if !hashType.CheckLength(len(key)) {
		return HostKey{}, fmt.Errorf("hash %s needs %d bytes for key, but got %d", hashType.Name, hashType.RequiredBytes, len(key))
	}

	crc := binary.LittleEndian.Uint32(keyWithCrc[len(keyWithCrc)-4:])
	calculatedCrc := crc32.ChecksumIEEE(key)
	if calculatedCrc != crc {
		return HostKey{}, fmt.Errorf("CRC-32 mismatch: stated crc is %08x, actual is %08x", crc, calculatedCrc)
	}

	if empty != "" {
		return HostKey{}, fmt.Errorf("key has unexpected string after the last ':': '%s'", empty)
	}

	return HostKey{
		Type: prefix,
		Hash: hashType,
		Key:  key,
	}, nil
}

type HostSnippets struct {
	tr   transport.Transport
	nqn  string
	conf KernelConfig
}

func (s Snippets) ListHosts(ctx context.Context) ([]string, error) {
	return s.conf.At("hosts").ListItems(ctx)
}

func (s Snippets) Host(hostNqn string) *HostSnippets {
	return &HostSnippets{
		tr:   s.tr,
		nqn:  hostNqn,
		conf: s.conf.At("hosts").At(hostNqn),
	}
}

func (s HostSnippets) CheckDhchap(ctx context.Context) (hasSupport bool, err error) {
	// debian 12 linux 6.1 doesn't seem to have DH-CHAP enabled by default
	// debian 13 linux 6.12 and debian 13 linux 6.16 both have this on by default
	return s.conf.At("dhchap_key").CheckExists(ctx)
}

func (s HostSnippets) Read(ctx context.Context) (*Host, error) {
	exists, err := s.conf.CheckExists(ctx)
	if err != nil {
		return nil, fmt.Errorf("CheckExists: %w", err)
	}
	if !exists {
		return nil, nil
	}

	hasDhchap, err := s.CheckDhchap(ctx)
	if err != nil {
		return nil, err
	}
	if !hasDhchap {
		// this server does not support host auth
		return &Host{
			Nqn:      s.nqn,
			NeedAuth: false,
		}, nil
	}

	dhChapKey, err := s.conf.At("dhchap_key").Read(ctx)
	if err != nil {
		return nil, err
	}
	dhChapControllerKey, err := s.conf.At("dhchap_ctrl_key").Read(ctx)
	if err != nil {
		return nil, err
	}
	hashType, err := s.conf.At("dhchap_hash").Read(ctx)
	if err != nil {
		return nil, err
	}
	dhGroup, err := s.conf.At("dhchap_dhgroup").Read(ctx)
	if err != nil {
		return nil, err
	}
	if dhGroup == "null" {
		dhGroup = ""
	}

	needAuth := false
	if dhChapKey != "" {
		needAuth = true
	}

	return &Host{
		Nqn:           s.nqn,
		NeedAuth:      needAuth,
		HostKey:       dhChapKey,
		ControllerKey: dhChapControllerKey,
		HashType:      hashType,
		DhGroup:       dhGroup,
	}, nil
}

func (s HostSnippets) ConfigureHost(ctx context.Context, c Host) error {
	if s.nqn != c.Nqn {
		return fmt.Errorf("nqn mismatch: '%s' != '%s'", s.nqn, c.Nqn)
	}

	err := c.Validate()
	if err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	err = s.conf.MakeDirectory(ctx)
	if err != nil {
		return err
	}
	if !c.NeedAuth {
		return nil
	}

	hasDhchap, err := s.CheckDhchap(ctx)
	if err != nil {
		return err
	}
	if !hasDhchap {
		return fmt.Errorf("kernel does not support DH-CHAP")
	}

	err = s.conf.SetAll(ctx, map[string]string{
		"dhchap_key":      c.HostKey,
		"dhchap_ctrl_key": c.ControllerKey,
		"dhchap_hash":     c.HashType,
		"dhchap_dhgroup":  c.DhGroup,
	})
	if err != nil {
		return fmt.Errorf("set attributes: %w", err)
	}

	return nil
}

func (s HostSnippets) Delete(ctx context.Context) error {
	return s.conf.DeleteDir(ctx)
}
