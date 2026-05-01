FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api ./api
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/context-compressor ./cmd/context-compressor

FROM scratch
COPY --from=build /out/context-compressor /context-compressor
EXPOSE 8080
ENTRYPOINT ["/context-compressor"]
