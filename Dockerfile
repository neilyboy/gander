FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.22-alpine AS backend
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/gander .

FROM debian:trixie-slim
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends adb apksigner default-jre-headless ca-certificates tzdata python3 python3-pil fonts-roboto-unhinted \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /data \
    && groupadd --system --gid 10001 gander \
    && useradd --system --uid 10001 --gid gander --home-dir /data --shell /usr/sbin/nologin gander \
    && chown gander:gander /data
COPY --from=backend /out/gander /usr/local/bin/gander
COPY themes/slate /usr/local/share/gander/themes/slate
USER gander
EXPOSE 8780
ENV GANDER_DATA=/data
ENV HOME=/data
VOLUME ["/data"]
ENTRYPOINT ["gander", "-listen", "0.0.0.0", "-port", "8780"]
