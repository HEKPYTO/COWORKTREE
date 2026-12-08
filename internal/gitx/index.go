package gitx

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var errIndexUnsupported = errors.New("index stat patch unsupported")

var errIndexCorrupt = errors.New("index stat patch corrupt index")

type patchStat struct {
	ctimeSec  uint32
	ctimeNsec uint32
	mtimeSec  uint32
	mtimeNsec uint32
	dev       uint32
	ino       uint32
	uid       uint32
	gid       uint32
	size      uint64
}

func patchTimes(sec, nsec int64) (uint32, uint32, error) {
	if int64(uint32(sec)) != sec {
		return 0, 0, fmt.Errorf("%w: time sec out of range", errIndexUnsupported)
	}
	if nsec > 999999999 {
		return 0, 0, fmt.Errorf("%w: time nsec out of range", errIndexUnsupported)
	}
	if int64(uint32(nsec)) != nsec {
		return 0, 0, fmt.Errorf("%w: time nsec out of range", errIndexUnsupported)
	}
	return uint32(sec), uint32(nsec), nil
}

func (r Repo) IndexPath(ctx context.Context) (string, error) {
	out, err := r.Output(ctx, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", err
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", fmt.Errorf("empty index path")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.dir(), p)
	}
	return filepath.Clean(p), nil
}

func (r Repo) ObjectFormat(ctx context.Context) (string, error) {
	out, err := r.Output(ctx, "rev-parse", "--show-object-format")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r Repo) ConfigBoolOrDefault(ctx context.Context, key string, def bool) (bool, error) {
	out, err := r.Output(ctx, "config", "--get", "--bool", key)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && strings.TrimSpace(string(out)) == "" {
			return def, nil
		}
		return def, err
	}
	return strings.TrimSpace(string(out)) == "true", nil
}
func patchWanted(name string, qualified map[string]bool) bool {
	if qualified == nil {
		return true
	}
	return qualified[name]
}

func patchIndexData(data []byte, root string, qualified map[string]bool) ([]byte, error) {
	if 32 > len(data) {
		return nil, fmt.Errorf("%w: short index", errIndexCorrupt)
	}
	if string(data[0:4]) != "DIRC" {
		return nil, fmt.Errorf("%w: bad signature", errIndexCorrupt)
	}
	if binary.BigEndian.Uint32(data[4:8]) != 2 {
		return nil, fmt.Errorf("%w: version %d", errIndexUnsupported, binary.BigEndian.Uint32(data[4:8]))
	}
	count := binary.BigEndian.Uint32(data[8:12])
	bodyEnd := len(data) - 20
	sum := sha1.Sum(data[:bodyEnd])
	if !bytes.Equal(sum[:], data[bodyEnd:]) {
		return nil, fmt.Errorf("%w: trailer mismatch", errIndexCorrupt)
	}
	out := make([]byte, len(data))
	copy(out, data)
	off := 12
	patched := 0
	for range count {
		if 62 > bodyEnd-off {
			return nil, fmt.Errorf("%w: truncated entry", errIndexCorrupt)
		}
		flags := binary.BigEndian.Uint16(out[off+60 : off+62])
		if flags>>14&1 == 1 {
			return nil, fmt.Errorf("%w: extended flags", errIndexUnsupported)
		}
		stage := (flags >> 12) & 3
		nameStart := off + 62
		nul := -1
		for pos := nameStart; pos != bodyEnd; pos++ {
			if out[pos] == 0 {
				nul = pos
				break
			}
		}
		if nul == -1 {
			return nil, fmt.Errorf("%w: unterminated name", errIndexCorrupt)
		}
		name := string(out[nameStart:nul])
		total := (62 + (nul - nameStart) + 8) / 8 * 8
		if total > bodyEnd-off {
			return nil, fmt.Errorf("%w: entry overruns index", errIndexCorrupt)
		}
		for pos := nul; pos != off+total; pos++ {
			if out[pos] != 0 {
				return nil, fmt.Errorf("%w: nonzero padding", errIndexCorrupt)
			}
		}
		if stage == 0 {
			if patchWanted(name, qualified) {
				n, err := patchEntryStat(out, off, root, name)
				if err != nil {
					return nil, err
				}
				if n {
					patched++
				}
			}
		}
		off = off + total
	}
	extOff := off
	for bodyEnd > extOff {
		if 8 > bodyEnd-extOff {
			return nil, fmt.Errorf("%w: truncated extension", errIndexCorrupt)
		}
		size := binary.BigEndian.Uint32(out[extOff+4 : extOff+8])
		extOff = extOff + 8
		if uint64(size) > uint64(bodyEnd-extOff) {
			return nil, fmt.Errorf("%w: extension overruns index", errIndexCorrupt)
		}
		extOff = extOff + int(size)
	}
	if extOff != bodyEnd {
		return nil, fmt.Errorf("%w: extension area mismatch", errIndexCorrupt)
	}
	if patched == 0 {
		if len(qualified) != 0 {
			return nil, fmt.Errorf("%w: no entries patched", errIndexUnsupported)
		}
	}
	sum = sha1.Sum(out[:bodyEnd])
	copy(out[bodyEnd:], sum[:])
	return out, nil
}
func patchEntryStat(out []byte, off int, root, name string) (bool, error) {
	if name == "" {
		return false, fmt.Errorf("%w: empty path", errIndexCorrupt)
	}
	if strings.HasPrefix(name, "/") {
		return false, fmt.Errorf("%w: absolute path %q", errIndexCorrupt, name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" {
			return false, fmt.Errorf("%w: empty component in %q", errIndexCorrupt, name)
		}
		if part == ".." {
			return false, fmt.Errorf("%w: dotdot in %q", errIndexCorrupt, name)
		}
	}
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	st, err := statForPatch(info)
	if err != nil {
		return false, err
	}
	if st.size > 0xFFFFFFFF {
		return false, fmt.Errorf("%w: size overflow for %q", errIndexUnsupported, name)
	}
	binary.BigEndian.PutUint32(out[off:off+4], st.ctimeSec)
	binary.BigEndian.PutUint32(out[off+4:off+8], st.ctimeNsec)
	binary.BigEndian.PutUint32(out[off+8:off+12], st.mtimeSec)
	binary.BigEndian.PutUint32(out[off+12:off+16], st.mtimeNsec)
	binary.BigEndian.PutUint32(out[off+16:off+20], st.dev)
	binary.BigEndian.PutUint32(out[off+20:off+24], st.ino)
	binary.BigEndian.PutUint32(out[off+28:off+32], st.uid)
	binary.BigEndian.PutUint32(out[off+32:off+36], st.gid)
	binary.BigEndian.PutUint32(out[off+36:off+40], uint32(st.size))
	return true, nil
}

func (r Repo) PatchIndexStat(ctx context.Context, worktreeRoot string, qualified map[string]bool) error {
	format, err := r.ObjectFormat(ctx)
	if err != nil {
		return err
	}
	if format != "sha1" {
		return fmt.Errorf("%w: object format %s", errIndexUnsupported, format)
	}
	path, err := r.IndexPath(ctx)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := patchIndexData(data, worktreeRoot, qualified)
	if err != nil {
		return err
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	return writeIndexAtomic(path, perm, out)
}

func writeIndexAtomic(path string, perm os.FileMode, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".coworktree-index-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	done := false
	defer func() {
		if !done {
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	done = true
	return nil
}
