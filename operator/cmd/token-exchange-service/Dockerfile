FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api ./api
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/token-exchange-service ./cmd/token-exchange-service

FROM scratch
COPY --from=build /out/token-exchange-service /token-exchange-service
EXPOSE 8080
ENTRYPOINT ["/token-exchange-service"]
