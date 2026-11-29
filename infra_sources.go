package main

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// skipped while packing sources: dependencies and build output are rebuilt in the instance
var sourceSkip = map[string]bool{
	"node_modules": true, ".venv": true, "build": true, ".svelte-kit": true, "dist": true,
	"__pycache__": true, ".pytest_cache": true, ".git": true, "target": true, "logs": true,
}

// secrets and local data never leave the operator's machine
func skipSourceFile(name string) bool {
	if strings.HasPrefix(name, ".env") {
		return true
	}
	switch filepath.Ext(name) {
	case ".pem", ".key", ".db", ".sqlite", ".sqlite3":
		return true
	}
	return false
}

// packSources writes the given repo directories (paths relative to root, kept as-is
// in the archive) to a tar.gz, skipping dependency and build directories.
func packSources(root string, dirs []string, out string) error {
	f, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, d := range dirs {
		err := filepath.WalkDir(filepath.Join(root, d), func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() && sourceSkip[e.Name()] {
				return filepath.SkipDir
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			if !e.IsDir() && skipSourceFile(e.Name()) {
				return nil
			}
			if !info.Mode().IsRegular() && !info.IsDir() {
				return nil // symlinks, sockets: not part of the sources
			}
			rel, _ := filepath.Rel(root, path)
			hdr, err := tar.FileInfoHeader(info, "")
			if err != nil {
				return err
			}
			hdr.Name = filepath.ToSlash(rel)
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			src, err := os.Open(path)
			if err != nil {
				return err
			}
			defer src.Close()
			_, err = io.Copy(tw, src)
			return err
		})
		if err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}
