// Package ui serves the standalone Magpie-inspired Web console mounted at /ui.
package ui

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed assets/*
var embeddedAssets embed.FS

// Handler returns an http.Handler serving the embedded /ui SPA and static assets.
// Every response says no-cache and carries a content-hash ETag, so a browser revalidates on each
// load, gets 304 while the build is unchanged and the new file as soon as it changes.
func Handler() http.Handler {
	sub, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		panic("ui: embedded assets sub-fs failed: " + err.Error())
	}
	etags, err := assetETags(sub)
	if err != nil {
		panic("ui: hashing embedded assets failed: " + err.Error())
	}
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		panic("ui: embedded index.html missing: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/ui")
		trimmed = strings.TrimPrefix(trimmed, "/")
		w.Header().Set("Cache-Control", "no-cache")

		// Serve index.html for /ui, /ui/, or any client-side route without a file extension.
		if trimmed == "" || !strings.Contains(path.Base(trimmed), ".") {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("ETag", etags["index.html"])
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
			return
		}

		// Ensure embedded static assets resolve relative to assets/ root.
		reqCopy := r.Clone(r.Context())
		reqCopy.URL.Path = "/" + trimmed
		if tag, ok := etags[trimmed]; ok {
			// http.FileServer answers If-None-Match from this header; embedded files have no modtime.
			w.Header().Set("ETag", tag)
		}
		fileServer.ServeHTTP(w, reqCopy)
	})
}

func assetETags(fsys fs.FS) (map[string]string, error) {
	etags := make(map[string]string)
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		etags[name] = `"` + hex.EncodeToString(sum[:12]) + `"`
		return nil
	})
	return etags, err
}
