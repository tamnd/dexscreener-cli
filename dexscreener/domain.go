package dexscreener

import (
	"context"
	"net/url"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go registers dexscreener as a kit Domain so a blank import in a
// multi-domain host (ant) enables the driver:
//
//	import _ "github.com/tamnd/dexscreener-cli/dexscreener"
//
// The Domain also builds the standalone dexscreener binary via NewApp.
func init() { kit.Register(Domain{}) }

// Domain is the DEXScreener driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme and the identity the single-site binary inherits.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "dexscreener",
		Hosts:  []string{Host, "dexscreener.com"},
		Identity: kit.Identity{
			Binary: "dexscreener",
			Short:  "Query DEX token pair data from DEXScreener",
			Long: `Query DEX token pair data from DEXScreener.

dexscreener reads public DEXScreener API data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools. No API
key, nothing to run alongside it.`,
			Site: "dexscreener.com",
			Repo: "https://github.com/tamnd/dexscreener-cli",
		},
	}
}

// Register installs the client factory and the three DEXScreener operations onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "query",
		Summary: "Search token pairs by name, symbol, or address",
		Args:    []kit.Arg{{Name: "query", Help: "token name, symbol, or address"}},
	}, searchPairs)

	kit.Handle(app, kit.OpMeta{
		Name:    "tokens",
		Group:   "query",
		Summary: "List pairs for a token contract address",
		Args:    []kit.Arg{{Name: "address", Help: "token contract address"}},
	}, tokenPairs)

	kit.Handle(app, kit.OpMeta{
		Name:     "pairs",
		Group:    "query",
		Single:   true,
		Resolver: true,
		URIType:  "pair",
		Summary:  "Get pair detail by chain and pair address",
		Args: []kit.Arg{
			{Name: "chain", Help: "chain ID (ethereum, bsc, polygon, etc.)"},
			{Name: "address", Help: "pair contract address"},
		},
	}, getPair)
}

// newClient builds a Client from the resolved kit Config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	return NewClient(c), nil
}

// --- input structs ---

type searchInput struct {
	Query  string  `kit:"arg" help:"token name, symbol, or address"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Client *Client `kit:"inject"`
}

type tokensInput struct {
	Address string  `kit:"arg" help:"token contract address"`
	Limit   int     `kit:"flag,inherit" help:"max results"`
	Client  *Client `kit:"inject"`
}

type pairsInput struct {
	Chain   string  `kit:"arg" help:"chain ID (ethereum, bsc, polygon, etc.)"`
	Address string  `kit:"arg" help:"pair contract address"`
	Client  *Client `kit:"inject"`
}

// --- handlers ---

func searchPairs(ctx context.Context, in searchInput, emit func(Pair) error) error {
	pairs, err := in.Client.Search(ctx, in.Query, in.Limit)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

func tokenPairs(ctx context.Context, in tokensInput, emit func(Pair) error) error {
	pairs, err := in.Client.GetTokenPairs(ctx, in.Address, in.Limit)
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

func getPair(ctx context.Context, in pairsInput, emit func(*Pair) error) error {
	pair, err := in.Client.GetPair(ctx, in.Chain, in.Address)
	if err != nil {
		return err
	}
	return emit(pair)
}

// --- Resolver ---

// Classify turns any accepted input into the canonical (uriType, id).
// - "0x..." address → ("address", addr)
// - "chain/0x..." → ("pair", "chain/addr")
// - anything else → ("query", input)
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("dexscreener: empty input")
	}
	// chain/0x... format
	if parts := strings.SplitN(input, "/", 2); len(parts) == 2 && strings.HasPrefix(parts[1], "0x") {
		return "pair", input, nil
	}
	// bare 0x address
	if strings.HasPrefix(input, "0x") {
		return "address", input, nil
	}
	return "query", input, nil
}

// Locate returns the canonical DEXScreener URL for a (uriType, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "pair":
		return "https://dexscreener.com/" + id, nil
	case "address":
		return "https://dexscreener.com/ethereum/" + id, nil
	case "query":
		return "https://dexscreener.com/search?q=" + url.QueryEscape(id), nil
	default:
		return "", errs.Usage("dexscreener has no resource type %q", uriType)
	}
}
