# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend
WORKDIR /src
RUN npm install -g npm@11.12.1
COPY . .
RUN npm ci && npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS backend
ARG TARGETOS
ARG TARGETARCH
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY backend/ .
COPY --from=frontend /src/.output/public/ ./web/
RUN go mod download && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -tags nodynamic -trimpath -ldflags="-s -w" -o /pichost .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && addgroup -S -g 10001 pichost && adduser -S -u 10001 -G pichost pichost && mkdir -p /data-v2 && chown pichost:pichost /data-v2
COPY --from=backend /pichost /usr/local/bin/pichost
ENV DATA_DIR=/data-v2 PORT=6892
USER 10001:10001
EXPOSE 6892
VOLUME ["/data-v2"]
HEALTHCHECK --interval=30s --timeout=5s CMD wget -q -O /dev/null "http://127.0.0.1:$PORT/api/health" || exit 1
ENTRYPOINT ["/usr/local/bin/pichost"]
