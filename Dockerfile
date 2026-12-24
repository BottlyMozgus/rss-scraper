# syntax=docker/dockerfile:1
# Build stage: compile static binary
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rss-scraper ./cmd/rss-scraper

# Runtime stage: alpine plus Chromium for rules with fetch mode "browser".
# Chromium and fonts add a few hundred MB; the binary itself stays pure Go.
# FTRSS_BROWSER_PATH is left unset so the binary auto-detects chromium-browser
# or chromium on PATH, whichever this alpine release ships.
FROM alpine:3.25
RUN apk add --no-cache ca-certificates tzdata chromium font-noto && adduser -D -u 568 app
COPY --from=build /out/rss-scraper /usr/local/bin/rss-scraper
USER app
WORKDIR /data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/rss-scraper"]
