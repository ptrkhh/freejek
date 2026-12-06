# Freejek in one small image: the web app (SvelteKit, static) served by the server (Go + PocketBase).
#   docker compose up -d --build
FROM node:22-alpine AS web
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# The server runs as a non-root user, so the files must be world-readable whatever the checkout's umask was.
RUN npm run build && chmod -R a+rX build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /freejek .

FROM alpine:3
# ca-certificates for the outgoing HTTPS calls: place search, routing, web push.
RUN apk add --no-cache ca-certificates && adduser -D -H freejek && mkdir /data && chown freejek /data
COPY --from=server /freejek /app/freejek
COPY --from=web /src/build /app/build
USER freejek
VOLUME /data
EXPOSE 8090
CMD ["sh", "-c", "/app/freejek superuser upsert \"$PB_ADMIN_EMAIL\" \"$PB_ADMIN_PASSWORD\" --dir=/data && exec /app/freejek serve --http=0.0.0.0:8090 --dir=/data --publicDir=/app/build"]
