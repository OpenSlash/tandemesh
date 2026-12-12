# A self-contained demo plane for app store review: the plane, agentd with the
# mock runner, and Litestream, which keeps the database in Cloud Storage so the
# service can scale to zero. Build from the repository root.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/tandemesh-plane ./cmd/tandemesh-agentd

FROM alpine:3.22
ARG LITESTREAM_VERSION=0.5.20
RUN apk add --no-cache ca-certificates curl jq \
 && curl -fsSL "https://github.com/benbjohnson/litestream/releases/download/v${LITESTREAM_VERSION}/litestream-${LITESTREAM_VERSION}-linux-x86_64.tar.gz" \
    | tar -xz -C /usr/local/bin litestream
COPY --from=build /out/ /app/
COPY deploy/review/start.sh deploy/review/seed.sh deploy/review/entrypoint.sh /app/
COPY deploy/review/litestream.yml /etc/litestream.yml
ENV TANDEMESH_DB_PATH=/data/tandemesh.db
EXPOSE 8080
ENTRYPOINT ["/app/entrypoint.sh"]
