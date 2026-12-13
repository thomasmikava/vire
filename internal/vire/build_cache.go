package vire

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxBuildBytes = 128 << 20
const buildInput = "/vire-build"

// Only the checkout step can produce a cache entry. Scenario data never shares
// a writable mount with the host. The host treats the bytes as an opaque file.
type buildCache struct {
	path, key string
	file      *os.File
}

func isolatedCapture(c Config, l LocalConfig) bool {
	return len(c.PassEnv) == 0 && len(l.Services) == 0 && l.Database == "isolated" && len(l.Accounts) == 0
}

func checkCacheConfig(c Config, l LocalConfig) error {
	if !c.CacheBuild {
		return nil
	}
	if !hasCommand(c.Checkout) || !isolatedCapture(c, l) {
		return errors.New("cacheBuild requires a project checkout, isolated data and no host environment, account overrides or external services")
	}
	return nil
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// One slot per side per review. A different commit, archive, effective config
// or content-addressed runtime forces a clean build, even after a rebase.
func newBuildCache(dir, side, archive, commit, image string, config Config) (*buildCache, error) {
	source, err := fileDigest(archive)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	key := digest([]byte(strings.Join([]string{"v1", source, commit, image, string(data)}, "\x00")))
	return &buildCache{path: filepath.Join(dir, "build-"+side), key: key}, nil
}

func (b *buildCache) hit() bool {
	info, err := os.Lstat(b.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxBuildBytes {
		return false
	}
	meta, err := os.ReadFile(b.path + ".digest")
	if err != nil || !strings.HasPrefix(string(meta), b.key+" ") {
		return false
	}
	got, err := fileDigest(b.path)
	return err == nil && string(meta) == b.key+" "+got
}

func (b *buildCache) close() {
	if b.file != nil {
		b.file.Close()
		os.Remove(b.file.Name())
	}
}

// The runner publishes the digest only after sending the entire artifact.
// An interrupted write or damaged entry is a miss, never a partial restore.
func (b *buildCache) store(chunk []byte, checksum string) error {
	if b.file == nil {
		f, err := os.CreateTemp(filepath.Dir(b.path), ".build-")
		if err != nil {
			return err
		}
		b.file = f
	}
	if len(chunk) > 0 {
		n, err := b.file.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
		if n+int64(len(chunk)) > maxBuildBytes {
			return errors.New("oversize build artifact")
		}
		if _, err = b.file.Write(chunk); err != nil {
			return err
		}
	}
	if checksum == "" {
		return nil
	}
	if err := b.file.Close(); err != nil {
		return err
	}
	got, err := fileDigest(b.file.Name())
	if err != nil || got != checksum {
		return errors.New("incomplete build artifact")
	}
	if err := replaceFile(b.file.Name(), b.path); err != nil {
		return err
	}
	return writeAtomic(b.path+".digest", []byte(b.key+" "+got))
}

func sendBuild(enc *json.Encoder, path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxBuildBytes {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 256<<10)
	for left := info.Size(); left > 0; {
		n, err := io.ReadFull(f, buf[:min(left, int64(len(buf)))])
		if err != nil {
			return nil
		}
		h.Write(buf[:n])
		if err := enc.Encode(message{BuildChunk: buf[:n]}); err != nil {
			return err
		}
		left -= int64(n)
	}
	return enc.Encode(message{BuildSHA: hex.EncodeToString(h.Sum(nil))})
}
