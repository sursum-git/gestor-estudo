FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=secret,id=ca_bundle,target=/etc/ssl/certs/ca-certificates.crt,required=false go mod download
COPY . .
RUN CGO_ENABLED=1 go test -trimpath -p 1 ./... && CGO_ENABLED=1 go build -p 1 -trimpath -o /gestor .

FROM debian:bookworm-slim
WORKDIR /srv
RUN install -d -m 700 -o 10001 -g 10001 /srv/data
COPY --from=build /gestor /usr/local/bin/gestor
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/gestor"]
