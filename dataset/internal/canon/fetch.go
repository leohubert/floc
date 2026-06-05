package canon

import (
	"crypto/sha1"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Client : HTTP avec cache sur disque (re-run rapide) + retry/backoff poli.
// "Scrape à jour" = lancer avec refresh=true (ou vider le cache).
type Client struct {
	cacheDir string
	refresh  bool
	hc       *http.Client
}

// userAgents : pool de User-Agent de navigateurs récents. Rotation par requête pour
// contourner les gardes anti-bot basiques (ex. EUR-Lex, qui répond parfois 202). Le
// contenu récupéré est mis en cache → le déterminisme du dump n'en dépend pas.
var userAgents = []string{
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:126.0) Gecko/20100101 Firefox/126.0",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/123.0.0.0 Safari/537.36",
}

var uaCounter atomic.Uint64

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
		req.Header.Set("User-Agent", userAgents[uaCounter.Add(1)%uint64(len(userAgents))])
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,application/json,*/*;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9,fr;q=0.8")
		req.Header.Set("Sec-Fetch-Dest", "document")
		req.Header.Set("Sec-Fetch-Mode", "navigate")
		req.Header.Set("Sec-Fetch-Site", "none")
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
