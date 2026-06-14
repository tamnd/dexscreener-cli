package dexscreener

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring, which need no network.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "dexscreener" {
		t.Errorf("Scheme = %q, want dexscreener", info.Scheme)
	}
	if info.Identity.Binary != "dexscreener" {
		t.Errorf("Identity.Binary = %q, want dexscreener", info.Identity.Binary)
	}
	if info.Identity.Site != "dexscreener.com" {
		t.Errorf("Identity.Site = %q, want dexscreener.com", info.Identity.Site)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in  string
		typ string
		id  string
	}{
		// bare 0x address
		{"0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640", "address", "0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640"},
		// chain/address pair
		{"ethereum/0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640", "pair", "ethereum/0x88e6A0c2dDD26FEEb64F039a2c41296FcB3f5640"},
		// symbol query
		{"PEPE", "query", "PEPE"},
		{"WETH", "query", "WETH"},
	}
	d := Domain{}
	for _, tc := range cases {
		typ, id, err := d.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}

	// empty input must error
	_, _, err := d.Classify("")
	if err == nil {
		t.Error("Classify('') = nil error, want error")
	}
}

func TestLocate(t *testing.T) {
	d := Domain{}

	url, err := d.Locate("pair", "ethereum/0xabc")
	if err != nil || url != "https://dexscreener.com/ethereum/0xabc" {
		t.Errorf("Locate(pair) = (%q, %v)", url, err)
	}

	url, err = d.Locate("address", "0xabc")
	if err != nil || url != "https://dexscreener.com/ethereum/0xabc" {
		t.Errorf("Locate(address) = (%q, %v)", url, err)
	}

	url, err = d.Locate("query", "PEPE weth")
	if err != nil {
		t.Errorf("Locate(query) error: %v", err)
	}
	if url == "" {
		t.Error("Locate(query) returned empty URL")
	}

	_, err = d.Locate("unknown", "foo")
	if err == nil {
		t.Error("Locate(unknown) = nil error, want error")
	}
}

func TestDomainRegistered(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h.Domain("dexscreener"); !ok {
		t.Fatal("dexscreener domain not registered")
	}
}
