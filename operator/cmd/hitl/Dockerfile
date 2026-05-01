FROM golang:1.24 AS builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /out/edgecore-hitl ./cmd/hitl

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/edgecore-hitl /edgecore-hitl
ENTRYPOINT ["/edgecore-hitl"]
