FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api ./api
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/litellm-proxy ./cmd/litellm-proxy

FROM scratch
COPY --from=build /out/litellm-proxy /litellm-proxy
EXPOSE 4000
ENTRYPOINT ["/litellm-proxy"]
