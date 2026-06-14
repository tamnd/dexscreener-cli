// Package dexscreener is the library behind the dexscreener command: the HTTP
// client, pacing, and the typed data models for the DEXScreener API.
//
// The DEXScreener API is open: no API key, no auth. This package wraps it with
// a rate-limited, retrying client that the kit operations consume.
package dexscreener

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Host is the DEXScreener API hostname.
const Host = "api.dexscreener.com"

const (
	baseURL          = "https://" + Host
	DefaultUserAgent = "dexscreener/dev (+https://github.com/tamnd/dexscreener-cli)"
)

// --- output types ---

// Pair is a single DEX trading pair record.
type Pair struct {
	PairAddress    string  `json:"pair_address" kit:"id"`
	Chain          string  `json:"chain"`
	DEX            string  `json:"dex"`
	BaseSymbol     string  `json:"base_symbol"`
	BaseAddress    string  `json:"base_address"`
	QuoteSymbol    string  `json:"quote_symbol"`
	PriceUSD       string  `json:"price_usd"`
	PriceChange24h float64 `json:"price_change_24h_pct"`
	Volume24h      float64 `json:"volume_24h_usd"`
	Liquidity      float64 `json:"liquidity_usd"`
	Txns24h        int     `json:"txns_24h"`
	CreatedAt      int64   `json:"created_at_unix"`
}

// --- wire types ---

type wireSearchResponse struct {
	Pairs []wirePair `json:"pairs"`
}

type wirePairResponse struct {
	Pair  *wirePair  `json:"pair"`
	Pairs []wirePair `json:"pairs"`
}

type wirePair struct {
	ChainID       string        `json:"chainId"`
	DexID         string        `json:"dexId"`
	PairAddress   string        `json:"pairAddress"`
	BaseToken     wireToken     `json:"baseToken"`
	QuoteToken    wireToken     `json:"quoteToken"`
	PriceUsd      string        `json:"priceUsd"`
	PriceChange   wirePriceChg  `json:"priceChange"`
	Volume        wireVolume    `json:"volume"`
	Txns          wireTxns      `json:"txns"`
	Liquidity     wireLiquidity `json:"liquidity"`
	PairCreatedAt int64         `json:"pairCreatedAt"`
}

type wireToken struct {
	Address string `json:"address"`
	Symbol  string `json:"symbol"`
	Name    string `json:"name"`
}

type wirePriceChg struct {
	H24 float64 `json:"h24"`
}

type wireVolume struct {
	H24 float64 `json:"h24"`
}

type wireTxns struct {
	H24 wireTxnCount `json:"h24"`
}

type wireTxnCount struct {
	Buys  int `json:"buys"`
	Sells int `json:"sells"`
}

type wireLiquidity struct {
	USD float64 `json:"usd"`
}

func convertPair(w wirePair) Pair {
	return Pair{
		PairAddress:    w.PairAddress,
		Chain:          w.ChainID,
		DEX:            w.DexID,
		BaseSymbol:     w.BaseToken.Symbol,
		BaseAddress:    w.BaseToken.Address,
		QuoteSymbol:    w.QuoteToken.Symbol,
		PriceUSD:       w.PriceUsd,
		PriceChange24h: w.PriceChange.H24,
		Volume24h:      w.Volume.H24,
		Liquidity:      w.Liquidity.USD,
		Txns24h:        w.Txns.H24.Buys + w.Txns.H24.Sells,
		CreatedAt:      w.PairCreatedAt,
	}
}

// --- config and client ---

// Config holds constructor parameters for Client.
type Config struct {
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults for the DEXScreener API.
func DefaultConfig() Config {
	return Config{
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Retries:   3,
		Timeout:   15 * time.Second,
	}
}

// Client is a rate-limited HTTP client for the DEXScreener API.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// Search queries DEXScreener for pairs matching query. Returns up to limit results
// (0 = all, max 30 from the API).
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Pair, error) {
	u := baseURL + "/latest/dex/search?q=" + query
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wireSearchResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode search response: %w", err)
	}
	pairs := make([]Pair, 0, len(resp.Pairs))
	for _, w := range resp.Pairs {
		pairs = append(pairs, convertPair(w))
	}
	if limit > 0 && limit < len(pairs) {
		pairs = pairs[:limit]
	}
	return pairs, nil
}

// GetTokenPairs returns the pairs for a token contract address.
func (c *Client) GetTokenPairs(ctx context.Context, address string, limit int) ([]Pair, error) {
	u := baseURL + "/latest/dex/tokens/" + address
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wireSearchResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode tokens response: %w", err)
	}
	pairs := make([]Pair, 0, len(resp.Pairs))
	for _, w := range resp.Pairs {
		pairs = append(pairs, convertPair(w))
	}
	if limit > 0 && limit < len(pairs) {
		pairs = pairs[:limit]
	}
	return pairs, nil
}

// GetPair returns the pair for the given chain and pair address.
// The API may return either {"pair":{...}} or {"pairs":[...]}; both are handled.
func (c *Client) GetPair(ctx context.Context, chain, address string) (*Pair, error) {
	u := baseURL + "/latest/dex/pairs/" + chain + "/" + address
	body, err := c.get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp wirePairResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode pair response: %w", err)
	}
	if resp.Pair != nil {
		p := convertPair(*resp.Pair)
		return &p, nil
	}
	if len(resp.Pairs) > 0 {
		p := convertPair(resp.Pairs[0])
		return &p, nil
	}
	return nil, fmt.Errorf("pair not found: %s/%s", chain, address)
}

// get fetches rawURL with retry/backoff.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			wait := backoff(attempt)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
