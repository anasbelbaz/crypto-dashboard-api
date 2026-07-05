// Command api is a small HTTP service that proxies crypto market data from
// CoinGecko and serves it to the Svelte frontend as clean, cached JSON.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// coin describes one tracked asset. GeckoID is the CoinGecko id; Color is the
// validated categorical hue the frontend paints its chart with.
type coin struct {
	Symbol  string `json:"symbol"`
	Label   string `json:"label"`
	GeckoID string `json:"-"`
	Color   string `json:"color"`
}

// coins is the tracked set. Base has no native token (it is an Ethereum L2), so
// it is represented by Aerodrome (AERO), the flagship Base-native DeFi token.
// Change a GeckoID here to track a different asset — nothing else needs editing.
//
// Colors are the 8 validated categorical hues from the data-viz palette. Each
// card is a single-series chart, so a hue may repeat across cards (identity
// comes from the card title, not color) once all 8 slots are in use.
var coins = []coin{
	{Symbol: "ETH", Label: "Ethereum", GeckoID: "ethereum", Color: "#2a78d6"},
	{Symbol: "BASE", Label: "Base (AERO)", GeckoID: "aerodrome-finance", Color: "#1baf7a"},
	{Symbol: "HYPE", Label: "Hyperliquid", GeckoID: "hyperliquid", Color: "#eda100"},
	{Symbol: "AVAX", Label: "Avalanche", GeckoID: "avalanche-2", Color: "#008300"},
	{Symbol: "ARB", Label: "Arbitrum", GeckoID: "arbitrum", Color: "#4a3aa7"},
	{Symbol: "BTC", Label: "Bitcoin", GeckoID: "bitcoin", Color: "#eb6834"},
	{Symbol: "SOL", Label: "Solana", GeckoID: "solana", Color: "#e87ba4"},
	{Symbol: "BNB", Label: "BNB", GeckoID: "binancecoin", Color: "#e34948"},
	{Symbol: "SUI", Label: "Sui", GeckoID: "sui", Color: "#2a78d6"},
	{Symbol: "OP", Label: "Optimism", GeckoID: "optimism", Color: "#e34948"},
	{Symbol: "LINK", Label: "Chainlink", GeckoID: "chainlink", Color: "#1baf7a"},
	{Symbol: "UNI", Label: "Uniswap", GeckoID: "uniswap", Color: "#e87ba4"},
}

// market is the shape the frontend consumes: one entry per coin.
type market struct {
	Symbol    string    `json:"symbol"`
	Label     string    `json:"label"`
	Color     string    `json:"color"`
	Price     float64   `json:"price"`
	Change24h float64   `json:"change24h"`
	Change7d  float64   `json:"change7d"`
	Sparkline []float64 `json:"sparkline"`
}

// geckoMarket mirrors the fields we need from CoinGecko's /coins/markets rows.
type geckoMarket struct {
	ID                string  `json:"id"`
	CurrentPrice      float64 `json:"current_price"`
	PriceChangePct24h float64 `json:"price_change_percentage_24h_in_currency"`
	PriceChangePct7d  float64 `json:"price_change_percentage_7d_in_currency"`
	Sparkline         struct {
		Price []float64 `json:"price"`
	} `json:"sparkline_in_7d"`
}

// cache holds the last successful response so we serve fast and stay well under
// CoinGecko's free-tier rate limit.
type cache struct {
	mu      sync.Mutex
	data    []market
	fetched time.Time
}

const cacheTTL = 60 * time.Second

func (c *cache) get() ([]market, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Since(c.fetched) < cacheTTL && c.data != nil {
		return c.data, nil
	}

	fresh, err := fetchMarkets()
	if err != nil {
		if c.data != nil {
			return c.data, nil // serve stale rather than fail
		}
		return nil, err
	}
	c.data = fresh
	c.fetched = time.Now()
	return fresh, nil
}

func fetchMarkets() ([]market, error) {
	ids := make([]string, len(coins))
	for i, c := range coins {
		ids[i] = c.GeckoID
	}

	q := url.Values{}
	q.Set("vs_currency", "usd")
	q.Set("ids", strings.Join(ids, ","))
	q.Set("sparkline", "true")
	q.Set("price_change_percentage", "24h,7d")
	endpoint := "https://api.coingecko.com/api/v3/coins/markets?" + q.Encode()

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("coingecko returned %s", resp.Status)
	}

	var rows []geckoMarket
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return nil, err
	}

	byID := make(map[string]geckoMarket, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}

	// Preserve the configured order rather than CoinGecko's.
	out := make([]market, 0, len(coins))
	for _, c := range coins {
		g := byID[c.GeckoID]
		out = append(out, market{
			Symbol:    c.Symbol,
			Label:     c.Label,
			Color:     c.Color,
			Price:     g.CurrentPrice,
			Change24h: g.PriceChangePct24h,
			Change7d:  g.PriceChangePct7d,
			Sparkline: g.Sparkline.Price,
		})
	}
	return out, nil
}

func withCORS(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h(w, r)
	}
}

func main() {
	addr := ":8080"
	if v := os.Getenv("PORT"); v != "" {
		addr = ":" + v
	}
	store := &cache{}

	http.HandleFunc("/api/markets", withCORS(func(w http.ResponseWriter, r *http.Request) {
		data, err := store.get()
		if err != nil {
			http.Error(w, `{"error":"upstream unavailable"}`, http.StatusBadGateway)
			log.Println("fetch error:", err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"updatedAt": time.Now().UTC().Format(time.RFC3339),
			"markets":   data,
		})
	}))

	http.HandleFunc("/api/health", withCORS(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	}))

	log.Printf("crypto-dashboard api listening on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}
