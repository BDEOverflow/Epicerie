# Architecture and data flow

## Components

- `src/` contains the React + TypeScript interface, menu, basket, and checkout.
  Vite serves the frontend and proxies `/api` requests to Go.
- `api/` contains the Go HTTP API. `/healthz` is the health check and
  `/api/checkout` validates checkout requests, `/api/stock` returns the levels, `/api/shop` says whether the shop is open. The
  admin changes it through `/api/admin/shop`.
- `api/stock.go` keeps a SQLite ledger of stock movements. A level is the sum of
  a product's movements.
- `admin.html` and `src/admin/` are the stock admin page. `api/admin.go` serves
  `/api/admin/stock`, protected by the `ADMIN_TOKEN` bearer token. The browser
  keeps the token in `localStorage` for one week.
- `api/bot.go` is a Discord bot: it announces each start and opens or closes the
  shop from a button or the `/epicerie` command.
- `api/delivery.go` keeps the delivery people and their Discord user IDs in
  SQLite. Checkout gets the names only; the admin page gets and adds both.
- `public/products/` contains local product images used by the menu.

The frontend keeps the basket in `localStorage` and the checkout fields in
memory. The basket is emptied once the API accepts the order. There are no
accounts, and the server stores no customer details. The database holds stock
movements only. `api/discord.go` has the bot post each order, with the buyer name and
room, shows who took it, and keeps only the buyer and delivery_person once it is delivered.

## Price and checkout flow

1. The menu displays prices in `src/catalog.ts`, stored as integer euro cents.
2. The browser sends product IDs and quantities to `/api/checkout`; it does not
   submit prices as authoritative values.
3. Go validates the request and calculates the total from its own catalog in
   `api/main.go`.
4. The API takes the stock in one transaction, and answers 409 if any item is
   short. A failed payment link gives the stock back.
5. For cash, the API returns the calculated total. For online payment, `api/sumup.go` creates a SumUp Hosted Checkout from that
   same total and returns the hosted URL.
6. The browser redirects to SumUp. The API key remains on the Go server.

An online order waits in the `held_orders` table, name and room included, for at
most one hour (24 hours if Discord fails). Two things can settle it: SumUp calls
`/api/sumup/webhook`, or the buyer returns to `PUBLIC_URL/?commande=<token>` and
the frontend posts the token to `/api/checkout/confirm`. Both ask SumUp for the
checkout status and send the order to Discord only when it is `PAID`, once. The
webhook is unsigned, so nothing in its body is trusted.

The SumUp API key is an authentication secret. The merchant code identifies the
merchant but is not itself an authentication secret. For local development,
these are loaded from `api/.env`; `.env` is ignored by Git. In deployments,
provide them through the hosting platform's secret environment configuration.
Never put either value in React code or expose them in API responses.

When a delivery person clicks Refuser on a paid online order, the bot asks the
checkout server to refund the buyer: `RefundOrder` in `api/orders.go` finds the
`held_orders` record, and `api/sumup.go` refunds the checkout's successful
transaction through `POST /v1.0/merchants/{merchant_code}/payments/{transaction_id}/refunds`. The refund is
marked in the record once SumUp accepts it, so clicking again never refunds
twice; a failed refund can be retried by clicking Refuser again. Cash orders
and expired records have nothing to refund, and the restock from a refusal
works with or without SumUp.

The checkout sends a generic description and does not send the buyer's name or
room to SumUp. They go to Discord only. Beyond the
temporary row above, no order is kept.

## Important invariants

- Keep each product ID and `priceCents` identical in `src/catalog.ts` and the
  Go catalog in `api/main.go`.
- The Go catalog is authoritative for checkout totals; never trust a price
  supplied by the browser.
- Keep credentials server-side and avoid adding order/customer persistence
  without an explicit product decision.
