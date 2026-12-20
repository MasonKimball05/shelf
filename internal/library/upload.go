package library

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Uploads in progress are hidden files (so scans skip them), renamed when complete.
const partialPattern = ".shelf-upload-*.part"

var (
	ErrExists  = errors.New("a file with that name is already there")
	ErrBadName = errors.New("not a media file name")
	ErrPartial = errors.New("the upload was cut short")
)

// Windows treats these names as devices, whatever their extension.
var reserved = []string{"con", "prn", "aux", "nul",
	"com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
	"lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9"}

// CleanName turns a name from a request into one that's safe to create: a single
// media file name, with no folder, drive, stream (a colon on NTFS) or device in it.
func CleanName(name string) (string, error) {
	if !utf8.ValidString(name) {
		return "", ErrBadName
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	// Windows drops trailing dots and spaces; a leading dot would hide it from scans.
	name = strings.TrimRight(strings.TrimLeft(name, ". "), ". ")
	ext := filepath.Ext(name)
	stem := strings.TrimRight(strings.TrimSuffix(name, ext), ". ")
	if stem == "" || KindOf(name) == "" {
		return "", ErrBadName
	}
	if device, _, _ := strings.Cut(strings.ToLower(stem), "."); slices.Contains(reserved, strings.TrimSpace(device)) {
		stem = "_" + stem
	}
	// 255 is the limit for one name on NTFS, APFS and ext4 (in bytes on ext4).
	for len(stem)+len(ext) > 240 {
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	return stem + ext, nil
}

// Receive saves an upload into the top of a root and indexes it. Nothing appears
// under its real name until all size bytes have arrived, and an existing file is
// never replaced.
func (l *Library) Receive(root, name string, body io.Reader, size int64) (File, error) {
	name, err := CleanName(name)
	if err != nil {
		return File{}, err
	}
	i := slices.IndexFunc(l.roots, func(r Root) bool { return r.Name == root })
	if i < 0 {
		return File{}, fs.ErrNotExist
	}
	dir := l.roots[i].Path
	target := filepath.Join(dir, name)
	if exists(target) { // before taking gigabytes that have nowhere to go
		return File{}, ErrExists
	}

	tmp, err := os.CreateTemp(dir, partialPattern)
	if err != nil {
		return File{}, err
	}
	defer os.Remove(tmp.Name()) // a no-op once it's renamed
	written, err := io.Copy(tmp, body)
	if err == nil && written != size {
		err = ErrPartial
	}
	if err == nil {
		err = tmp.Chmod(0o644) // CreateTemp's 0600 would hide it from other accounts
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return File{}, err
	}

	// Rename replaces on every OS, so two uploads of one name have to take turns.
	l.receiving.Lock()
	defer l.receiving.Unlock()
	if exists(target) {
		return File{}, ErrExists
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return File{}, err
	}
	_ = l.Scan() // also links a subtitle file to its video, and the other way round
	f, ok := l.Get(ID(root, name))
	if !ok {
		return File{}, fs.ErrNotExist
	}
	return f, nil
}

// CleanPartials removes uploads that were cut off by shelf stopping.
func (l *Library) CleanPartials(root string) {
	for _, r := range l.roots {
		if r.Name != root {
			continue
		}
		entries, _ := os.ReadDir(r.Path)
		for _, e := range entries {
			if ok, _ := filepath.Match(partialPattern, e.Name()); ok && e.Type().IsRegular() {
				_ = os.Remove(filepath.Join(r.Path, e.Name()))
			}
		}
	}
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}
