# Epicerie

Epicerie is a small BDE ordering website for snacks and drinks. Visitors can
browse the menu, add products to a basket, and check out with cash or a SumUp
hosted payment page when SumUp is configured.

The frontend is React + TypeScript; the checkout API is Go. The project has no
accounts, database, or persistent order storage.

## Run locally

Requirements: Node.js with npm, and Go.

Start the API in one terminal:

```sh
cd api
cp -n .env.example .env
chmod 600 .env
go run .
```

For online payments, add `SUMUP_API_KEY` and `SUMUP_MERCHANT_CODE` to `api/.env`.
The API key is secret; never put it in frontend code or commit `.env`. Cash
checkout works without SumUp credentials.

Start the website in a second terminal from the project root:

```sh
npm install
npm run dev
```

Open [http://localhost:5173](http://localhost:5173). Vite proxies API requests
to the Go server on `localhost:8080`.

## Project guides

- [Architecture and data flow](docs/architecture.md)
- [Adding products and features](docs/development.md)
