# syntax=docker/dockerfile:1
# Development build only. The stable v1 Dockerfile remains untouched.
FROM node:22-alpine AS frontend
WORKDIR /src
RUN npm install -g npm@11.12.1
COPY . .
RUN npm ci
RUN PICHOST_GO_BUILD=true npx nuxt generate

FROM golang:1.23-alpine AS backend
WORKDIR /src
COPY backend/ .
COPY --from=frontend /src/.output/public/ ./web/
ENV GOTOOLCHAIN=local
RUN go mod tidy && CGO_ENABLED=0 go test -tags nodynamic ./... && CGO_ENABLED=0 go build -tags nodynamic -trimpath -ldflags="-s -w" -o /pichost .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && addgroup -S pichost && adduser -S -G pichost pichost && mkdir -p /data-v2 && chown pichost:pichost /data-v2
COPY --from=backend /pichost /usr/local/bin/pichost
ENV DATA_DIR=/data-v2 PORT=6892
USER pichost
EXPOSE 6892
VOLUME ["/data-v2"]
HEALTHCHECK --interval=30s --timeout=5s CMD wget -q -O /dev/null http://127.0.0.1:6892/api/health || exit 1
ENTRYPOINT ["/usr/local/bin/pichost"]
