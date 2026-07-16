FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alpaca-mcp-server ./cmd/alpaca-mcp-server

FROM alpine:3.22

RUN adduser -D -H -u 10001 alpaca
USER alpaca
COPY --from=build /out/alpaca-mcp-server /usr/local/bin/alpaca-mcp-server
EXPOSE 8000
ENTRYPOINT ["alpaca-mcp-server"]
