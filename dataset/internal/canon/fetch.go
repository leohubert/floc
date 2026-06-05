package canon

import (
	"crypto/sha1"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Client : HTTP avec cache sur disque (re-run rapide) + retry/backoff poli.
// "Scrape à jour" = lancer avec refresh=true (ou vider le cache).
type Client struct {
	cacheDir string
	refresh  bool
	hc       *http.Client
}

const userAgent = "floc-dataset/1.0 (open-source wine cellar; contact leohub@live.fr)"

// ClientOptions : dépendances du client HTTP caché.
type ClientOptions struct {
	CacheDir string // cache HTTP sur disque (re-run rapide)
	Refresh  bool   // ignore le cache (scrape à jour)
}

func NewClient(opts ClientOptions) *Client {
	return &Client{cacheDir: opts.CacheDir, refresh: opts.Refresh, hc: &http.Client{Timeout: 90 * time.Second}}
}

// Get renvoie le corps de l'URL, depuis le cache si disponible (sauf refresh).
func (c *Client) Get(url string) ([]byte, error) {
	sum := sha1.Sum([]byte(url))
	cachePath := filepath.Join(c.cacheDir, fmt.Sprintf("%x", sum))
	if !c.refresh {
		if b, err := os.ReadFile(cachePath); err == nil {
			return b, nil
		}
	}
	b, err := c.fetch(url)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.cacheDir, 0o755); err == nil {
		_ = os.WriteFile(cachePath, b, 0o644)
	}
	return b, nil
}

func (c *Client) fetch(url string) ([]byte, error) {
	backoff := 2 * time.Second
	var lastErr error
	for attempt := range 4 {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json, text/html, text/csv, */*")
		resp, err := c.hc.Do(req)
		if err != nil {
			lastErr = err
		} else {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == 200 && len(body) > 0 {
				return body, nil
			}
			lastErr = fmt.Errorf("HTTP %d (%d o) sur %s", resp.StatusCode, len(body), url)
			// 202 = rendu asynchrone EUR-Lex (corps vide) → transitoire ; sinon 429/5xx.
			transitory := resp.StatusCode == 202 || resp.StatusCode == 429 || resp.StatusCode >= 500
			if !transitory {
				return nil, lastErr
			}
		}
		log.Printf("fetch retry (%v) dans %s — %v", attempt+1, backoff, lastErr)
		time.Sleep(backoff)
		backoff *= 2
	}
	return nil, lastErr
}
