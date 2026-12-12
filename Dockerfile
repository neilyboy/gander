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

FROM alpine:3.21
RUN apk add --no-cache android-tools ca-certificates tzdata && adduser -D -H -u 10001 gander && mkdir -p /data && chown gander:gander /data
COPY --from=backend /out/gander /usr/local/bin/gander
USER gander
EXPOSE 8780
ENV GANDER_DATA=/data
ENV HOME=/data
VOLUME ["/data"]
ENTRYPOINT ["gander", "-listen", "0.0.0.0", "-port", "8780"]
