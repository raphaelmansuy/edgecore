FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/hello-agent .

FROM scratch
COPY --from=build /out/hello-agent /hello-agent
EXPOSE 8080
ENTRYPOINT ["/hello-agent"]
