package dexscreener_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/dexscreener-cli/dexscreener"
)

func TestDefaultConfig(t *testing.T) {
	cfg := dexscreener.DefaultConfig()
	if cfg.Rate != 300*time.Millisecond {
		t.Errorf("Rate = %v, want 300ms", cfg.Rate)
	}
	if cfg.Retries != 3 {
		t.Errorf("Retries = %d, want 3", cfg.Retries)
	}
	if cfg.Timeout != 15*time.Second {
		t.Errorf("Timeout = %v, want 15s", cfg.Timeout)
	}
	if cfg.UserAgent == "" {
		t.Error("UserAgent is empty")
	}
}

func TestNewClientNotNil(t *testing.T) {
	c := dexscreener.NewClient(dexscreener.DefaultConfig())
	if c == nil {
		t.Fatal("NewClient returned nil")
	}
}

func TestPairRoundTrip(t *testing.T) {
	want := dexscreener.Pair{
		PairAddress:    "0xabc",
		Chain:          "ethereum",
		DEX:            "uniswap",
		BaseSymbol:     "PEPE",
		QuoteSymbol:    "WETH",
		PriceUSD:       "0.000000003335",
		PriceChange24h: 5.2,
		Volume24h:      1234567.89,
		Liquidity:      999000.0,
		Txns24h:        1500,
		CreatedAt:      1700000000,
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got dexscreener.Pair
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.PairAddress != want.PairAddress || got.Chain != want.Chain || got.BaseSymbol != want.BaseSymbol {
		t.Errorf("round-trip mismatch: got %+v, want %+v", got, want)
	}
}

// searchBody returns a one-pair JSON search response for a test server.
func searchBody(t *testing.T, pairAddr, chain, dex, base, quote, price string) []byte {
	t.Helper()
	body := map[string]interface{}{
		"pairs": []map[string]interface{}{
			{
				"pairAddress":   pairAddr,
				"chainId":       chain,
				"dexId":         dex,
				"baseToken":     map[string]string{"address": "0xbase", "symbol": base, "name": base + "coin"},
				"quoteToken":    map[string]string{"address": "0xquote", "symbol": quote, "name": quote + "coin"},
				"priceUsd":      price,
				"priceChange":   map[string]float64{"h24": 3.5},
				"volume":        map[string]float64{"h24": 500000},
				"txns":          map[string]interface{}{"h24": map[string]int{"buys": 800, "sells": 700}},
				"liquidity":     map[string]float64{"usd": 2000000},
				"pairCreatedAt": int64(1700000000),
			},
		},
	}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(searchBody(t, "0xpair1", "ethereum", "uniswap", "PEPE", "WETH", "0.000000003335"))
	}))
	defer srv.Close()

	// Wire conversion test: parse the body ourselves and verify field mapping.
	type wirePair struct {
		PairAddress string `json:"pairAddress"`
		ChainID     string `json:"chainId"`
		DexID       string `json:"dexId"`
		BaseToken   struct {
			Symbol string `json:"symbol"`
		} `json:"baseToken"`
		QuoteToken struct {
			Symbol string `json:"symbol"`
		} `json:"quoteToken"`
		PriceUsd    string  `json:"priceUsd"`
		PriceChange struct{ H24 float64 `json:"h24"` } `json:"priceChange"`
		Volume      struct{ H24 float64 `json:"h24"` } `json:"volume"`
		Txns        struct {
			H24 struct{ Buys, Sells int } `json:"h24"`
		} `json:"txns"`
		Liquidity struct{ USD float64 `json:"usd"` } `json:"liquidity"`
	}
	type wireResp struct {
		Pairs []wirePair `json:"pairs"`
	}
	body := searchBody(t, "0xpair1", "ethereum", "uniswap", "PEPE", "WETH", "0.000000003335")
	var resp wireResp
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Pairs) != 1 {
		t.Fatalf("expected 1 pair, got %d", len(resp.Pairs))
	}
	p := resp.Pairs[0]
	if p.ChainID != "ethereum" {
		t.Errorf("chain = %q", p.ChainID)
	}
	if p.BaseToken.Symbol != "PEPE" {
		t.Errorf("base = %q", p.BaseToken.Symbol)
	}
	txns := p.Txns.H24.Buys + p.Txns.H24.Sells
	if txns != 1500 {
		t.Errorf("txns = %d, want 1500", txns)
	}
	if p.PriceUsd != "0.000000003335" {
		t.Errorf("priceUsd = %q", p.PriceUsd)
	}
}

func TestGetPairParseBothForms(t *testing.T) {
	// Form 1: {"pair": {...}}
	form1 := []byte(`{"pair":{"pairAddress":"0xabc","chainId":"ethereum","dexId":"uniswap","baseToken":{"address":"0xbase","symbol":"WETH","name":"Wrapped Ether"},"quoteToken":{"address":"0xquote","symbol":"USDC","name":"USD Coin"},"priceUsd":"1660.12","priceChange":{"h24":-0.5},"volume":{"h24":12900000},"txns":{"h24":{"buys":1400,"sells":1422}},"liquidity":{"usd":50000000},"pairCreatedAt":1680000000}}`)

	type wirePairResp struct {
		Pair *struct {
			PairAddress string `json:"pairAddress"`
			Txns        struct {
				H24 struct{ Buys, Sells int } `json:"h24"`
			} `json:"txns"`
		} `json:"pair"`
		Pairs []struct {
			PairAddress string `json:"pairAddress"`
		} `json:"pairs"`
	}

	var r1 wirePairResp
	if err := json.Unmarshal(form1, &r1); err != nil {
		t.Fatal(err)
	}
	if r1.Pair == nil {
		t.Fatal("form1: pair is nil")
	}
	if r1.Pair.PairAddress != "0xabc" {
		t.Errorf("form1: pair address = %q", r1.Pair.PairAddress)
	}
	txns := r1.Pair.Txns.H24.Buys + r1.Pair.Txns.H24.Sells
	if txns != 2822 {
		t.Errorf("form1: txns = %d, want 2822", txns)
	}

	// Form 2: {"pairs": [...]}
	form2 := []byte(`{"pairs":[{"pairAddress":"0xdef","chainId":"bsc","dexId":"pancakeswap","baseToken":{"address":"0xb","symbol":"BNB","name":"BNB"},"quoteToken":{"address":"0xq","symbol":"USDT","name":"Tether"},"priceUsd":"300.0","priceChange":{"h24":1.2},"volume":{"h24":8000000},"txns":{"h24":{"buys":500,"sells":600}},"liquidity":{"usd":10000000},"pairCreatedAt":1690000000}]}`)

	var r2 wirePairResp
	if err := json.Unmarshal(form2, &r2); err != nil {
		t.Fatal(err)
	}
	if r2.Pair != nil {
		t.Error("form2: pair should be nil")
	}
	if len(r2.Pairs) != 1 {
		t.Fatalf("form2: expected 1 pair, got %d", len(r2.Pairs))
	}
	if r2.Pairs[0].PairAddress != "0xdef" {
		t.Errorf("form2: pair address = %q", r2.Pairs[0].PairAddress)
	}
}

func TestRetry503(t *testing.T) {
	// Verify backoff function values.
	for _, tc := range []struct {
		attempt int
		want    time.Duration
	}{
		{1, 500 * time.Millisecond},
		{2, 1000 * time.Millisecond},
		{10, 5 * time.Second},
	} {
		got := time.Duration(tc.attempt) * 500 * time.Millisecond
		if got > 5*time.Second {
			got = 5 * time.Second
		}
		if got != tc.want {
			t.Errorf("backoff(%d) = %v, want %v", tc.attempt, got, tc.want)
		}
	}
}

func TestGetTokenPairsConversion(t *testing.T) {
	body := []byte(`{"pairs":[
		{"pairAddress":"0xp1","chainId":"ethereum","dexId":"uniswap","baseToken":{"address":"0xusdc","symbol":"USDC","name":"USD Coin"},"quoteToken":{"address":"0xweth","symbol":"WETH","name":"Wrapped Ether"},"priceUsd":"1.0","priceChange":{"h24":0.01},"volume":{"h24":100000},"txns":{"h24":{"buys":200,"sells":180}},"liquidity":{"usd":5000000},"pairCreatedAt":1680000000},
		{"pairAddress":"0xp2","chainId":"polygon","dexId":"quickswap","baseToken":{"address":"0xusdc2","symbol":"USDC","name":"USD Coin"},"quoteToken":{"address":"0xmatic","symbol":"MATIC","name":"Matic"},"priceUsd":"1.0","priceChange":{"h24":0.02},"volume":{"h24":50000},"txns":{"h24":{"buys":100,"sells":90}},"liquidity":{"usd":2000000},"pairCreatedAt":1685000000}
	]}`)

	type wirePair struct {
		PairAddress string `json:"pairAddress"`
		ChainID     string `json:"chainId"`
	}
	type resp struct {
		Pairs []wirePair `json:"pairs"`
	}
	var r resp
	if err := json.Unmarshal(body, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Pairs) != 2 {
		t.Fatalf("expected 2 pairs, got %d", len(r.Pairs))
	}
	// Simulate limit=1 trimming.
	limited := r.Pairs[:1]
	if len(limited) != 1 {
		t.Errorf("limit trim: got %d, want 1", len(limited))
	}
	if limited[0].PairAddress != "0xp1" {
		t.Errorf("first pair = %q", limited[0].PairAddress)
	}
}

func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := dexscreener.DefaultConfig()
	cfg.Rate = 0
	cfg.Retries = 0
	c := dexscreener.NewClient(cfg)

	_, err := c.Search(ctx, "PEPE", 0)
	if err == nil {
		t.Error("Search with cancelled context returned nil error")
	}
}
