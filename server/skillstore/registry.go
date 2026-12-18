package skillstore

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrRegistry: FromRegistry found the files or the lock do not match.
var ErrRegistry = errors.New("skillstore: registry files do not match the lock")

var commitSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// RegistryMain is the file a registry skill's Content comes from.
const RegistryMain = "SKILL.md"

// FromRegistry is a Version of the registry skill name, made from files the
// product fetched from the Skill Forge registry at commit (a full 40-character
// commit sha), checked against lock, that commit's registry-lock.json. The
// file set must be the lock's exactly, each file must have the lock's
// sha256, and the lock's per-file hashes must make its package integrity.
// SKILL.md becomes Content and every other file goes in Files; Version is the
// lock's version and Source "skill-forge@<commit>".
//
// The commit authenticates the lock, as in Skill Forge's own installer:
// fetch the lock and the files at the same pinned commit, over TLS.
func FromRegistry(lock []byte, name, commit string, files map[string]string) (Version, error) {
	if !commitSHA.MatchString(commit) {
		return Version{}, fmt.Errorf("%w: commit must be a full 40-character sha", ErrRegistry)
	}
	pkg, err := findPackage(lock, name)
	if err != nil {
		return Version{}, err
	}
	if len(files) != len(pkg.files) {
		return Version{}, fmt.Errorf("%w: %s has %d files, the lock %d", ErrRegistry, name, len(files), len(pkg.files))
	}
	tree := make([]string, 0, len(pkg.files))
	for _, f := range pkg.files {
		text, ok := files[f.name]
		if !ok {
			return Version{}, fmt.Errorf("%w: %s is missing %s", ErrRegistry, name, f.name)
		}
		if integrity(text) != f.hash {
			return Version{}, fmt.Errorf("%w: %s/%s has another sha256", ErrRegistry, name, f.name)
		}
		tree = append(tree, f.name+"\x00"+f.hash)
	}
	if integrity(strings.Join(tree, "\n")) != pkg.Integrity {
		return Version{}, fmt.Errorf("%w: %s integrity", ErrRegistry, name)
	}
	content, ok := files[RegistryMain]
	if !ok {
		return Version{}, fmt.Errorf("%w: %s has no %s", ErrRegistry, name, RegistryMain)
	}
	var extra map[string]string
	for n, text := range files {
		if n == RegistryMain {
			continue
		}
		if extra == nil {
			extra = map[string]string{}
		}
		extra[n] = text
	}
	return NewVersion(name, pkg.Version, "skill-forge@"+commit, content, extra)
}

// integrity is the lock's hash form: sha256- and the base64 digest.
func integrity(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}

type lockFile struct{ name, hash string }

type lockPackage struct {
	Name      string          `json:"name"`
	Version   string          `json:"version"`
	Type      string          `json:"type"`
	Integrity string          `json:"integrity"`
	Files     json.RawMessage `json:"files"`
	files     []lockFile
}

// findPackage is the lock's skill package called name, with its files in the
// lock's order (the order its integrity is computed in).
func findPackage(lock []byte, name string) (lockPackage, error) {
	var doc struct {
		Packages map[string]lockPackage `json:"packages"`
	}
	if err := json.Unmarshal(lock, &doc); err != nil {
		return lockPackage{}, fmt.Errorf("%w: lock: %v", ErrRegistry, err)
	}
	var found []lockPackage
	for _, p := range doc.Packages {
		if p.Type == "skill" && p.Name == name {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return lockPackage{}, fmt.Errorf("%w: %d skills called %s in the lock", ErrRegistry, len(found), name)
	}
	p := found[0]
	files, err := orderedFiles(p.Files)
	if err != nil || len(files) == 0 || p.Version == "" {
		return lockPackage{}, fmt.Errorf("%w: lock entry for %s", ErrRegistry, name)
	}
	p.files = files
	return p, nil
}

// orderedFiles reads a JSON object of name to hash, keeping key order.
func orderedFiles(raw json.RawMessage) ([]lockFile, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("files is not an object")
	}
	var out []lockFile
	seen := map[string]bool{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, _ := t.(string)
		var hash string
		if err := dec.Decode(&hash); err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, errors.New("duplicate file")
		}
		seen[name] = true
		out = append(out, lockFile{name, hash})
	}
	return out, nil
}
