# Epicerie

Epicerie is a small BDE ordering website for snacks and drinks. The frontend is
React and TypeScript, the checkout API is Go with a SQLite stock database. There
are no accounts, and the server stores no customer details.

This guide deploys it on one Debian or Ubuntu server:

```text
browser --HTTPS--> nginx --+--> /var/www/epicerie        (static frontend)
                           +--> 127.0.0.1:8080 /api/     (Go API) --> SumUp
```

Replace `epicerie.example.com` with your domain everywhere.

## Run with Docker Compose

```sh
cp -n api/.env.example .env   # then fill it in
chmod 600 .env
docker compose up -d --build
docker compose exec api epicerie-api stock add red-bull 24 coca-cola 10
```

The shop listens on `127.0.0.1:8081` and the admin page on `127.0.0.1:8082`.
Change them with `SHOP_PORT` and `ADMIN_PORT`. Put an HTTPS reverse proxy in
front, one domain per port, and set `PUBLIC_URL` to the shop address. The proxy
must send `X-Forwarded-For`, or all buyers share one rate limit.

Variables come from the shell, then `.env`, then `api/.env`, in that order of
precedence. Both files are optional.

On Dokploy, set the variables in the Environment tab and add two domains on the
`web` service: port 80 for the shop, port 8081 for the admin page.

Only the API opens the SQLite database, which lives in the `data` volume. The
volume survives `docker compose down`; `docker compose down -v` deletes it.

## Requirements

- A server with `sudo` access
- A DNS record pointing your domain to that server, with ports 80 and 443 open
- Node.js 20.19+ or 22.12+ with npm
- Go 1.26+ (the Go package in your distribution may be older, check `go version`)
- nginx, rsync and certbot:

```sh
sudo apt install nginx rsync certbot python3-certbot-nginx
```

## 1. Build

From the project root:

```sh
npm ci
npm run build
go test -C api ./...
CGO_ENABLED=0 go build -C api -trimpath -o /tmp/epicerie-api .
```

This produces the frontend in `dist/` and the API binary in
`/tmp/epicerie-api`.

## 2. Install the files

```sh
sudo install -m 755 /tmp/epicerie-api /usr/local/bin/epicerie-api
sudo install -d /var/www/epicerie
sudo rsync -a --delete --chmod=D755,F644 dist/ /var/www/epicerie/
```

## 3. Configure the API

Create the environment file once. Running this command again overwrites your
credentials.

```sh
sudo install -D -m 600 api/.env.example /etc/epicerie/api.env
sudoedit /etc/epicerie/api.env
```

| Variable | Value |
|---|---|
| `SUMUP_API_KEY` | SumUp API key. Secret: never commit it or put it in frontend code |
| `SUMUP_MERCHANT_CODE` | SumUp merchant code |
| `PUBLIC_URL` | Site address, such as `https://epicerie.example.com`. Required with SumUp |
| `LISTEN_ADDR` | Optional, defaults to `127.0.0.1:8080` |
| `ADMIN_TOKEN` | Secret for the admin page, 32+ characters (`openssl rand -hex 32`). Empty disables it |
| `DISCORD_BOT_TOKEN`, `DISCORD_CHANNEL_ID` | Discord bot that receives the orders, see below. Set both or neither. Empty sends nothing |
| `DB_PATH` | Set by the systemd unit below. Do not set it here |

Set both SumUp variables or neither. With only one, the API refuses to start.
With neither, cash checkout works and online payment returns an error.

## 4. Run the API with systemd

Create `/etc/systemd/system/epicerie-api.service`:

```ini
[Unit]
Description=Epicerie checkout API
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/epicerie-api
EnvironmentFile=/etc/epicerie/api.env
DynamicUser=yes
StateDirectory=epicerie
Environment=DB_PATH=/var/lib/epicerie/stock.db
Restart=on-failure
RestartSec=2
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes

[Install]
WantedBy=multi-user.target
```

Start it and check that it answers:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now epicerie-api
curl -i http://127.0.0.1:8080/healthz
```

The expected status is `204 No Content`.

## Discord bot

The bot posts a status message each time the API starts, with a button to close
or reopen the shop. It also posts each order to that channel, with a
**Je livre** button. It adds who is delivering and shows a **Livré** button,
which replaces the whole message with one line naming the buyer and who
delivered. `/epicerie` shows the state from any channel, and
`/epicerie action:ouvrir` or `fermer` changes it.

1. On <https://discord.com/developers/applications>, create an application. In
   **Bot**, copy the token. It is a secret.
2. Copy the **Application ID** from **General Information**, replace
   `APPLICATION_ID` in this URL, and open it to invite the bot:

   ```text
   https://discord.com/oauth2/authorize?client_id=APPLICATION_ID&scope=bot+applications.commands&permissions=19456
   ```

   `19456` grants **View Channels**, **Send Messages** and **Embed Links**. If
   the channel is private, also give the bot access to it.
3. In Discord, enable **Settings > Advanced > Developer Mode**, then right-click
   the channel and **Copy Channel ID**.
4. Set both variables and restart the API.

Anyone on the server can use the command and the button, so keep the bot on a
server private to the shop team. The bot opens an outgoing connection, so nginx
needs no change. It does not announce a stop or a crash.

## Manage the stock

Every product starts at zero and shows as sold out until you add stock. Run the
command as the service user, so the database files keep the right owner:

```sh
stock() {
  sudo systemd-run --pipe --quiet -p DynamicUser=yes -p User=epicerie-api \
    -p StateDirectory=epicerie -E DB_PATH=/var/lib/epicerie/stock.db \
    /usr/local/bin/epicerie-api stock "$@"
}

stock                                 # show levels
stock add red-bull 24 haribo 10       # receive a delivery
stock add red-bull -1                 # correct a count
```

Product IDs are the ones in `src/catalog.ts`. Each change is a row in the
`stock_movements` table: `sale`, `release` or `manual`.

## 5. Configure nginx

Create `/etc/nginx/sites-available/epicerie`:

```nginx
limit_req_zone $binary_remote_addr zone=checkout:10m rate=1r/s;

server {
    listen 80;
    listen [::]:80;
    server_name epicerie.example.com;

    root /var/www/epicerie;
    index index.html;
    charset utf-8;
    server_tokens off;

    add_header X-Content-Type-Options "nosniff" always;
    add_header X-Frame-Options "DENY" always;
    add_header Referrer-Policy "strict-origin-when-cross-origin" always;

    gzip on;
    gzip_types text/css application/javascript image/svg+xml application/json;

    # the admin page is only served on its own subdomain
    location = /admin.html {
        return 404;
    }

    location / {
        try_files $uri $uri/ /index.html;
        expires -1;
    }

    # Vite puts a content hash in these file names, so they can be cached for long
    location /assets/ {
        try_files $uri =404;
        expires 1y;
    }

    location = /api/checkout {
        limit_req zone=checkout burst=20 nodelay;
        limit_req_status 429;
        error_page 429 @rate_limited;
        client_max_body_size 16k;

        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location = /api/checkout/confirm {
        limit_req zone=checkout burst=20 nodelay;
        client_max_body_size 1k;

        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location = /api/sumup/webhook {
        client_max_body_size 4k;

        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location = /api/stock {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location = /api/shop {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location = /api/delivery-people {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location = /healthz {
        proxy_pass http://127.0.0.1:8080;
    }

    # The frontend expects JSON errors, not the default nginx HTML page
    location @rate_limited {
        default_type application/json;
        return 429 '{"error":"Trop de requêtes, réessayez dans un instant."}';
    }
}
```

The rate limit is per IP address. A school network often puts every student
behind one address, so raise `rate` and `burst` if real orders get refused.

Enable the site:

```sh
sudo ln -s /etc/nginx/sites-available/epicerie /etc/nginx/sites-enabled/epicerie
sudo nginx -t
sudo systemctl reload nginx
```

### Admin subdomain

Point `admin.epicerie.example.com` to the server, then add this to the same
nginx file:

```nginx
limit_req_zone $binary_remote_addr zone=admin:1m rate=5r/s;

server {
    listen 80;
    listen [::]:80;
    server_name admin.epicerie.example.com;

    root /var/www/epicerie;
    index admin.html;
    charset utf-8;
    server_tokens off;

    add_header X-Content-Type-Options "nosniff" always;
    add_header X-Frame-Options "DENY" always;
    add_header Referrer-Policy "no-referrer" always;

    location / {
        try_files $uri $uri/ =404;
        expires -1;
    }

    location = /api/shop {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }

    location /api/admin/ {
        limit_req zone=admin burst=20 nodelay;
        client_max_body_size 1k;

        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
    }
}
```

The admin page also closes and reopens the shop. A closed shop hides the products
and refuses orders. It stays closed until you switch it back.

Its **Livreurs** page adds delivery people with a name and a Discord user ID
(Discord: **Developer Mode**, then right-click the person, **Copy User ID**).
Adding an existing name replaces its ID. The first start fills the list from
`api/delivery_people.json`, or from `DELIVERY_PEOPLE_FILE` if set; after that the
database is the only source.

The browser remembers the token for one week. Use "Quitter" on a shared computer.

Never use the admin page over plain HTTP: the token travels in every request.
Run step 6 for this domain before you log in. To change the token, edit
`/etc/epicerie/api.env` and restart the API.

Locally, set `ADMIN_TOKEN` in `api/.env` and open
<http://localhost:5173/admin.html>.

## 6. Enable HTTPS

```sh
sudo certbot --nginx -d epicerie.example.com --redirect
sudo certbot --nginx -d admin.epicerie.example.com --redirect
```

Certbot edits the nginx file to add the certificate and the HTTP to HTTPS
redirect, and renews the certificate automatically. If you later replace the
file with the version above, run this command again.

## 7. Verify

```sh
curl -I https://epicerie.example.com/
curl -i https://epicerie.example.com/healthz
curl -i https://epicerie.example.com/api/checkout \
  -H 'Content-Type: application/json' \
  -d '{"name":"Test","room":"A1","payment_method":"cash","items":[{"product_id":"haribo","quantity":1}]}'
```

Expected results: `200`, then `204`, then `200` with
`{"status":"accepted","total_cents":100}`. That request is a real order: add
stock first, then correct it with `stock add haribo 1`.

## Update a deployment

```sh
git pull
```

Then run steps 1 and 2 again, and restart the API:

```sh
sudo systemctl restart epicerie-api
```

## Troubleshooting

| Symptom | Check |
|---|---|
| `502 Bad Gateway` | `sudo systemctl status epicerie-api` |
| API does not start | `sudo journalctl -u epicerie-api -n 50` |
| Online payment unavailable | Both SumUp variables in `/etc/epicerie/api.env`, then restart |
| `Impossible de créer le lien de paiement.` | The SumUp HTTP status in the API logs |
| `403` or `500` on the site | `sudo tail /var/log/nginx/error.log` and the permissions of `/var/www/epicerie` |

## Known limits

- Orders are not stored. The BDE only receives them as Discord messages, with
  the buyer name and room: limit who can read that channel. If Discord is down,
  orders are refused. Marking an order delivered erases its details except the buyer and delivery_person.
- An online order is sent to the BDE once SumUp reports it paid. SumUp calls
  `PUBLIC_URL/api/sumup/webhook`, so the buyer may close the tab. This needs an
  HTTPS `PUBLIC_URL`; locally, only the button back from SumUp sends the order.
- SumUp shows a button back to the site, there is no automatic redirect.
- An online order holds its stock for one hour. Without a return, the stock comes
  back and the order is forgotten.

## Run locally

Start the API:

```sh
cd api
cp -n .env.example .env
chmod 600 .env
go run .
```

Add some stock, or every product shows as sold out:

```sh
go run . stock add red-bull 24 haribo 10
```

In a second terminal, from the project root:

```sh
npm install
npm run dev
```

Open <http://localhost:5173>. Vite proxies API requests to `localhost:8080`.

## Project guides

- [Architecture and data flow](docs/architecture.md)
- [Adding products and features](docs/development.md)
