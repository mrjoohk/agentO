package gitx

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Repository features a managed run's work trees treat in their own way
// (draft 2.1 and F06, AT77). A work tree that "git worktree add" makes does
// not check out submodules: their folders stay empty. Files stored with Git
// LFS come into a work tree, and go back into a commit, only through the
// lfs filter, which needs git-lfs, the filter's configuration and the
// objects on this PC.

// Submodules returns the submodules of rev: the paths its .gitmodules names
// that are gitlinks in its tree, sorted. A revision without .gitmodules has
// none.
func Submodules(ctx context.Context, r Runner, dir, rev string) ([]string, error) {
	res, err := r.Run(ctx, Cmd{Dir: dir, OK: []int{128}, Args: readOnly("cat-file", "-t", rev+":.gitmodules")})
	if err != nil || res.Code != 0 || strings.TrimSpace(string(res.Stdout)) != "blob" {
		return nil, err
	}
	res, err = r.Run(ctx, Cmd{Dir: dir, OK: []int{1}, Args: readOnly("config", "--blob", rev+":.gitmodules", "-z", "--get-regexp", `^submodule\..*\.path$`)})
	if err != nil || res.Code != 0 {
		return nil, err
	}
	var named []string
	for _, entry := range strings.Split(string(res.Stdout), "\x00") {
		if _, p, ok := strings.Cut(entry, "\n"); ok && p != "" {
			named = append(named, strings.TrimSuffix(p, "/"))
		}
	}
	if len(named) == 0 {
		return nil, nil
	}
	res, err = r.Run(ctx, Cmd{Dir: dir, Args: readOnly(append([]string{"ls-tree", "-z", "--full-tree", rev, "--"}, named...)...)})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, entry := range strings.Split(string(res.Stdout), "\x00") {
		meta, p, ok := strings.Cut(entry, "\t")
		if ok && strings.HasPrefix(meta, "160000 ") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// LFS says how a revision uses Git LFS and whether this PC can check out
// and commit its LFS files.
type LFS struct {
	// Used: an attributes file of the revision sends files through
	// "filter=lfs".
	Used bool
	// Tool: "git lfs" runs here.
	Tool bool
	// Filter: the lfs filter is configured for the repository (git lfs
	// install): without it a work tree holds the pointer files, and a
	// changed LFS file would be committed as a plain blob.
	Filter bool
	// Files counts the revision's LFS files (known only with the tool).
	Files int
	// Missing are LFS files of the revision whose object is not on this PC:
	// checking them out would fetch them from the LFS server.
	Missing []string
}

// Ready reports whether work trees of the revision can be made here.
func (l LFS) Ready() bool { return !l.Used || (l.Tool && l.Filter && len(l.Missing) == 0) }

// LFSStatus looks at rev's use of Git LFS in the repository at dir.
func LFSStatus(ctx context.Context, r Runner, dir, rev string) (LFS, error) {
	var l LFS
	res, err := r.Run(ctx, Cmd{Dir: dir, OK: []int{1}, Args: readOnly("grep", "-l", "-z", "-F", "-e", "filter=lfs", rev, "--",
		".gitattributes", ":(glob)**/.gitattributes")})
	if err != nil || res.Code != 0 || len(bytes.TrimSpace(res.Stdout)) == 0 {
		return l, err
	}
	l.Used = true
	if res, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"lfs", "version"}}); err == nil && res.Code == 0 {
		l.Tool = true
	}
	res, err = r.Run(ctx, Cmd{Dir: dir, OK: []int{1}, Args: readOnly("config", "-z", "--get-regexp", `^filter\.lfs\.(process|smudge|clean)$`)})
	if err != nil {
		return l, err
	}
	keys := map[string]bool{}
	for _, entry := range strings.Split(string(res.Stdout), "\x00") {
		if k, v, ok := strings.Cut(entry, "\n"); ok && strings.TrimSpace(v) != "" {
			keys[strings.ToLower(k)] = true
		}
	}
	l.Filter = keys["filter.lfs.process"] || (keys["filter.lfs.smudge"] && keys["filter.lfs.clean"])
	if !l.Tool {
		return l, nil
	}
	env, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"lfs", "env"}})
	if err != nil {
		return l, err
	}
	media := ""
	sc := bufio.NewScanner(bytes.NewReader(env.Stdout))
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "LocalMediaDir="); ok {
			media = v
		}
	}
	files, err := r.Run(ctx, Cmd{Dir: dir, Args: []string{"lfs", "ls-files", "--long", rev}})
	if err != nil {
		return l, err
	}
	sc = bufio.NewScanner(bytes.NewReader(files.Stdout))
	for sc.Scan() {
		// "<oid> <*|-> <path>"
		fields := strings.SplitN(strings.TrimRight(sc.Text(), "\r"), " ", 3)
		if len(fields) != 3 || len(fields[0]) < 5 {
			continue
		}
		l.Files++
		oid, p := fields[0], fields[2]
		if media == "" {
			l.Missing = append(l.Missing, p)
			continue
		}
		if _, err := os.Stat(filepath.Join(media, oid[0:2], oid[2:4], oid)); err != nil {
			l.Missing = append(l.Missing, p)
		}
	}
	return l, nil
}
