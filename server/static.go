package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

//go:embed all:web
var webFS embed.FS

type asset struct {
	data   []byte
	gz     []byte
	ctype  string
	etag   string
	imm    bool
	status int
	page   bool
}

type Static struct {
	files map[string]*asset
	index *asset
	site  string
	pages map[string]*asset // rendered index.html per route
}

func compressible(ct string) bool {
	return strings.HasPrefix(ct, "text/") || strings.Contains(ct, "javascript") || strings.Contains(ct, "json") || strings.Contains(ct, "svg") || strings.Contains(ct, "xml")
}

func NewStatic(site string) (*Static, error) {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	s := &Static{files: map[string]*asset{}, site: strings.TrimRight(site, "/"), pages: map[string]*asset{}}
	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(sub, p)
		if err != nil {
			return err
		}
		ct := mime.TypeByExtension(path.Ext(p))
		if ct == "" {
			ct = "application/octet-stream"
		}
		sum := sha256.Sum256(b)
		a := &asset{data: b, ctype: ct, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, imm: strings.HasPrefix(p, "assets/")}
		if compressible(ct) && len(b) > 512 {
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			zw.Write(b)
			zw.Close()
			if buf.Len() < len(b) {
				a.gz = buf.Bytes()
			}
		}
		s.files["/"+p] = a
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.index = s.files["/index.html"]
	if s.index == nil {
		return nil, fs.ErrNotExist
	}
	all := append([]page{adminPage, notFoundPage}, pages...)
	for _, pg := range all {
		s.pages[pg.path+"|"+pg.title] = s.render(pg, pg.path)
	}
	s.files["/robots.txt"] = textAsset(robotsTxt(s.site), "text/plain; charset=utf-8")
	s.files["/sitemap.xml"] = textAsset(sitemapXML(s.site), "application/xml; charset=utf-8")
	return s, nil
}

func textAsset(body, ct string) *asset {
	sum := sha256.Sum256([]byte(body))
	return &asset{data: []byte(body), ctype: ct, etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
}

// render returns index.html with the SEO tags of the given route.
func (s *Static) render(pg page, key string) *asset {
	body := strings.Replace(string(s.index.data), "<!--seo-->", pg.head(s.site, key), 1)
	a := textAsset(body, s.index.ctype)
	if len(a.data) > 512 {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(a.data)
		zw.Close()
		a.gz = buf.Bytes()
	}
	a.status = pg.status
	a.page = true
	return a
}

func (s *Static) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := path.Clean("/" + r.URL.Path)
	a := s.files[p]
	if a == nil {
		if strings.HasPrefix(p, "/assets/") || path.Ext(p) != "" {
			http.NotFound(w, r)
			return
		}
		pg := lookupPage(p)
		a = s.pages[pg.path+"|"+pg.title]
	}
	if a == nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.ctype)
	h.Set("ETag", a.etag)
	h.Set("Vary", "Accept-Encoding")
	if a.imm {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if a.page {
		h.Set("Cache-Control", "no-cache")
	} else {
		h.Set("Cache-Control", "public, max-age=3600")
	}
	if a.status == 404 {
		h.Set("Cache-Control", "no-cache")
	}
	if r.Header.Get("If-None-Match") == a.etag && a.status == 0 {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := a.data
	if a.gz != nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		h.Set("Content-Encoding", "gzip")
		body = a.gz
	}
	h.Set("Content-Length", itoa(len(body)))
	if a.status != 0 {
		w.WriteHeader(a.status)
	}
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func itoa(n int) string { return strconv.Itoa(n) }
