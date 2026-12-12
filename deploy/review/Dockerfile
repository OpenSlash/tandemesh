# A self-contained demo plane for app store review: the plane and agentd with
# the mock runner. The database is an external Postgres, so the service can
# scale to zero without losing pairings. Build from the repository root.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/tandemesh-plane ./cmd/tandemesh-agentd

FROM alpine:3.22
RUN apk add --no-cache ca-certificates curl jq
COPY --from=build /out/ /app/
COPY deploy/review/start.sh deploy/review/seed.sh /app/
WORKDIR /tmp
EXPOSE 8080
ENTRYPOINT ["/app/start.sh"]
