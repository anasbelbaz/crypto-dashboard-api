# crypto-dashboard-api

A small **Go** HTTP service that proxies crypto market data from CoinGecko and
serves it as clean, cached JSON. Backend for
[crypto-dashboard-web](https://github.com/anasbelbaz/crypto-dashboard-web).

Tracks 12 assets: **ETH, BASE (AERO), HYPE, AVAX, ARB, BTC, SOL, BNB, SUI, OP,
LINK, UNI**. Add or remove any by editing the `coins` list in `main.go` — nothing
else needs changing.

> Base is an Ethereum L2 with no native token, so it is represented by
> **Aerodrome (AERO)**, the flagship Base-native DeFi token.

## Run

```sh
go run .            # listens on :8080  (override with PORT=xxxx)
```

## How it works

Calls CoinGecko's `/coins/markets` once (price + 24h/7d change + a 7-day
sparkline for every coin in a single request), caches the result for 60s to stay
well under the free-tier rate limit, and reshapes it into JSON keyed by symbol.
If an upstream fetch fails it serves the last good response rather than erroring.

## Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/api/markets` | `{ updatedAt, markets: [{ symbol, label, color, price, change24h, change7d, sparkline[] }] }` |
| GET | `/api/health` | `{ "status": "ok" }` |

CORS is open (`*`) so the frontend can call it directly in development.

## Build

```sh
go build            # produces a single static binary
```

## License

MIT
