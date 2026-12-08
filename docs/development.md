# Adding products and features

## Add a product

1. Add the product to `products` in `src/catalog.ts`:
   - Choose a unique, stable `id`.
   - Set `priceCents` to an integer number of euro cents (for example, `150`
     means EUR 1.50).
   - Choose `snacks` or `boissons`, and add `detail` only when needed.
   - Add an image under `public/products/`, then reference it with a
     `/products/...` path and provide useful `imageAlt` text.
2. Add the same product ID, name and exact `priceCents` to the Go `catalog` in
   `api/main.go`. This server-side catalog determines the amount sent to SumUp.
   A new product starts sold out: add its stock with `stock add` (see the
   README).
3. Update or add API tests in `api/main_test.go` to cover the product and its
   expected total.
4. Verify the app:

   ```sh
   npm run build
   npm run lint
   cd api
   go test ./...
   go vet ./...
   ```

When changing a price, update both catalogs in the same change.

## Add a feature

1. Implement the user interface and in-memory state in `src/App.tsx`; keep
   presentation rules in `src/App.css`.
2. If the feature needs server behavior, add a typed request/response and
   handler in `api/main.go`. Validate input and calculate any money amounts on
   the server.
3. Keep secrets and third-party API calls in Go. Follow the
   `paymentLinkProvider` pattern for payment providers, use environment
   configuration, and test requests with a local HTTP test server rather than
   real credentials.
4. Add focused tests for new or changed behavior, then run the checks above.
5. Update [the architecture guide](architecture.md) if the data flow, storage,
   or security boundaries change.

## Payment changes

The current SumUp integration only creates a hosted checkout and redirects the
browser to it. Do not treat returning to the site as proof of payment. To
confirm payments, add server-side status verification or a verified webhook
flow before displaying a paid/fulfilled state. Keep the no-persistence
requirement in mind when deciding how checkout references and delivery details
will be handled.
