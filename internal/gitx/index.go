package gitx

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

var errIndexUnsupported = errors.New("index stat patch unsupported")

var errIndexCorrupt = errors.New("index stat patch corrupt index")
var indexLstat = os.Lstat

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

type indexEntry struct {
	off   int
	path  string
	oid   [20]byte
	flags uint16
}

func parseIndex(data []byte) ([]indexEntry, int, error) {
	if 32 > len(data) {
		return nil, 0, fmt.Errorf("%w: short index", errIndexCorrupt)
	}
	if string(data[0:4]) != "DIRC" {
		return nil, 0, fmt.Errorf("%w: bad signature", errIndexCorrupt)
	}
	if binary.BigEndian.Uint32(data[4:8]) != 2 {
		return nil, 0, fmt.Errorf("%w: version %d", errIndexUnsupported, binary.BigEndian.Uint32(data[4:8]))
	}
	count := binary.BigEndian.Uint32(data[8:12])
	bodyEnd := len(data) - 20
	sum := sha1.Sum(data[:bodyEnd])
	if !bytes.Equal(sum[:], data[bodyEnd:]) {
		return nil, 0, fmt.Errorf("%w: trailer mismatch", errIndexCorrupt)
	}
	var entries []indexEntry
	off := 12
	for range count {
		if 62 > bodyEnd-off {
			return nil, 0, fmt.Errorf("%w: truncated entry", errIndexCorrupt)
		}
		flags := binary.BigEndian.Uint16(data[off+60 : off+62])
		if flags>>14&1 == 1 {
			return nil, 0, fmt.Errorf("%w: extended flags", errIndexUnsupported)
		}
		nameStart := off + 62
		nul := -1
		for pos := nameStart; pos != bodyEnd; pos++ {
			if data[pos] == 0 {
				nul = pos
				break
			}
		}
		if nul == -1 {
			return nil, 0, fmt.Errorf("%w: unterminated name", errIndexCorrupt)
		}
		total := (62 + (nul - nameStart) + 8) / 8 * 8
		if total > bodyEnd-off {
			return nil, 0, fmt.Errorf("%w: entry overruns index", errIndexCorrupt)
		}
		for pos := nul; pos != off+total; pos++ {
			if data[pos] != 0 {
				return nil, 0, fmt.Errorf("%w: nonzero padding", errIndexCorrupt)
			}
		}
		entry := indexEntry{off: off, path: string(data[nameStart:nul]), flags: flags}
		copy(entry.oid[:], data[off+40:off+60])
		entries = append(entries, entry)
		off = off + total
	}
	extOff := off
	for bodyEnd > extOff {
		if 8 > bodyEnd-extOff {
			return nil, 0, fmt.Errorf("%w: truncated extension", errIndexCorrupt)
		}
		size := binary.BigEndian.Uint32(data[extOff+4 : extOff+8])
		extOff = extOff + 8
		if uint64(size) > uint64(bodyEnd-extOff) {
			return nil, 0, fmt.Errorf("%w: extension overruns index", errIndexCorrupt)
		}
		extOff = extOff + int(size)
	}
	if extOff != bodyEnd {
		return nil, 0, fmt.Errorf("%w: extension area mismatch", errIndexCorrupt)
	}
	return entries, bodyEnd, nil
}

type verifyResult struct {
	targets []string
	bad     []bool
	errs    []error
}

func (v verifyResult) finish() ([]string, error) {
	for _, err := range v.errs {
		if err != nil {
			return nil, err
		}
	}
	var mismatched []string
	for i, bad := range v.bad {
		if bad {
			mismatched = append(mismatched, v.targets[i])
		}
	}
	sort.Strings(mismatched)
	return mismatched, nil
}

func patchAndVerifyParsed(ctx context.Context, data []byte, entries []indexEntry, bodyEnd int, root string, qualified map[string]bool) ([]byte, verifyResult, error) {
	out := make([]byte, len(data))
	copy(out, data)
	type target struct {
		entry indexEntry
		full  string
	}
	var targets []target
	for _, e := range entries {
		if (e.flags>>12)&3 != 0 {
			continue
		}
		if !patchWanted(e.path, qualified) {
			continue
		}
		targets = append(targets, target{entry: e, full: filepath.Join(root, filepath.FromSlash(e.path))})
	}
	result := verifyResult{
		targets: make([]string, len(targets)),
		bad:     make([]bool, len(targets)),
		errs:    make([]error, len(targets)),
	}
	patchErrs := make([]error, len(targets))
	var patched atomic.Int64
	if len(targets) != 0 {
		workers := runtime.NumCPU()
		if workers > 4 {
			workers = 4
		}
		if workers > len(targets) {
			workers = len(targets)
		}
		var next atomic.Int64
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					i := next.Add(1) - 1
					if i >= int64(len(targets)) {
						return
					}
					idx := int(i)
					e := targets[idx].entry
					result.targets[idx] = e.path
					if err := validatePatchPath(e.path); err != nil {
						patchErrs[idx] = err
						result.bad[idx] = true
						continue
					}
					info, err := indexLstat(targets[idx].full)
					if err != nil {
						if os.IsNotExist(err) {
							result.bad[idx] = true
							continue
						}
						patchErrs[idx] = err
						result.bad[idx] = true
						continue
					}
					if !info.Mode().IsRegular() {
						result.bad[idx] = true
						continue
					}
					st, err := patchStatFor(info, e.path)
					if err != nil {
						patchErrs[idx] = err
						result.bad[idx] = true
						continue
					}
					writePatchStat(out, e.off, st)
					patched.Add(1)
					if cerr := ctx.Err(); cerr != nil {
						result.errs[idx] = cerr
						result.bad[idx] = true
						continue
					}
					match, herr := blobMatchesOpen(targets[idx].full, e.oid)
					if herr != nil {
						result.errs[idx] = herr
					}
					result.bad[idx] = !match
				}
			}()
		}
		wg.Wait()
	}
	for _, err := range patchErrs {
		if err != nil {
			return nil, verifyResult{}, err
		}
	}
	if patched.Load() == 0 && len(qualified) != 0 {
		return nil, verifyResult{}, fmt.Errorf("%w: no entries patched", errIndexUnsupported)
	}
	sum := sha1.Sum(out[:bodyEnd])
	copy(out[bodyEnd:], sum[:])
	return out, result, nil
}

func validatePatchPath(name string) error {
	if name == "" {
		return fmt.Errorf("%w: empty path", errIndexCorrupt)
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("%w: absolute path %q", errIndexCorrupt, name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" {
			return fmt.Errorf("%w: empty component in %q", errIndexCorrupt, name)
		}
		if part == ".." {
			return fmt.Errorf("%w: dotdot in %q", errIndexCorrupt, name)
		}
	}
	return nil
}

func patchStatFor(info os.FileInfo, name string) (patchStat, error) {
	st, err := statForPatch(info)
	if err != nil {
		return patchStat{}, err
	}
	if st.size > 0xFFFFFFFF {
		return patchStat{}, fmt.Errorf("%w: size overflow for %q", errIndexUnsupported, name)
	}
	return st, nil
}

func writePatchStat(out []byte, off int, st patchStat) {
	binary.BigEndian.PutUint32(out[off:off+4], st.ctimeSec)
	binary.BigEndian.PutUint32(out[off+4:off+8], st.ctimeNsec)
	binary.BigEndian.PutUint32(out[off+8:off+12], st.mtimeSec)
	binary.BigEndian.PutUint32(out[off+12:off+16], st.mtimeNsec)
	binary.BigEndian.PutUint32(out[off+16:off+20], st.dev)
	binary.BigEndian.PutUint32(out[off+20:off+24], st.ino)
	binary.BigEndian.PutUint32(out[off+28:off+32], st.uid)
	binary.BigEndian.PutUint32(out[off+32:off+36], st.gid)
	binary.BigEndian.PutUint32(out[off+36:off+40], uint32(st.size))
}

func (r Repo) PatchAndVerifyIndex(ctx context.Context, worktreeRoot string, qualified map[string]bool) ([]string, error) {
	var format, path string
	var formatErr, pathErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		format, formatErr = r.ObjectFormat(ctx)
	}()
	go func() {
		defer wg.Done()
		path, pathErr = r.IndexPath(ctx)
	}()
	wg.Wait()
	if formatErr != nil {
		return nil, formatErr
	}
	if format != "sha1" {
		return nil, fmt.Errorf("%w: object format %s", errIndexUnsupported, format)
	}
	if pathErr != nil {
		return nil, pathErr
	}
	mm, flush, err := r.patchAndVerifyIndex(ctx, worktreeRoot, qualified, format, path)
	if err != nil {
		if flush != nil {
			_ = flush()
		}
		return nil, err
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return mm, nil
}
func (r Repo) PatchAndVerifyIndexPre(ctx context.Context, worktreeRoot string, qualified map[string]bool, format, path string) ([]string, func() error, error) {
	if format != "sha1" {
		return nil, nil, fmt.Errorf("%w: object format %s", errIndexUnsupported, format)
	}
	return r.patchAndVerifyIndex(ctx, worktreeRoot, qualified, format, path)
}
func (r Repo) patchAndVerifyIndex(ctx context.Context, worktreeRoot string, qualified map[string]bool, format, path string) ([]string, func() error, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	entries, bodyEnd, err := parseIndex(data)
	if err != nil {
		return nil, nil, err
	}
	out, result, err := patchAndVerifyParsed(ctx, data, entries, bodyEnd, worktreeRoot, qualified)
	if err != nil {
		return nil, nil, err
	}
	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	if err := writeIndexAtomic(path, perm, out); err != nil {
		return nil, nil, err
	}
	flush := func() error { return syncIndexFile(path) }
	mm, err := result.finish()
	if err != nil {
		return nil, flush, err
	}
	return mm, flush, nil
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
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	done = true
	return nil
}
func syncIndexFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func blobMatchesOpen(path string, oid [20]byte) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !st.Mode().IsRegular() {
		return false, nil
	}
	h := sha1.New()
	if _, err := fmt.Fprintf(h, "blob %d\x00", st.Size()); err != nil {
		return false, err
	}
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return bytes.Equal(h.Sum(nil), oid[:]), nil
}
