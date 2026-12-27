FROM node:22-alpine AS frontend
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY index.html admin.html vite.config.ts tsconfig*.json ./
COPY public public
COPY src src
RUN npm run build

FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api ./
RUN CGO_ENABLED=0 go build -trimpath -o /epicerie-api .

FROM alpine:3 AS api
RUN adduser -D -H -u 10001 epicerie && install -d -o epicerie /data
COPY --from=backend /epicerie-api /usr/local/bin/epicerie-api
USER epicerie
ENV DB_PATH=/data/stock.db LISTEN_ADDR=0.0.0.0:8080
CMD ["epicerie-api"]

FROM nginx:stable-alpine AS web
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=frontend /src/dist /usr/share/nginx/html
