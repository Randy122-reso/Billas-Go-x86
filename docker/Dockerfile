# Billas Go v1.1 — Dockerfile app amd64 (§17.1): multi-stage, runtime scratch.
# Target dikunci linux/amd64; v2/v3 dilarang §0.4.
FROM --platform=linux/amd64 golang:1.23 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 \
    go build -trimpath -ldflags="-s -w -X github.com/Randy122-reso/Billas-Go-x86/internal/config.Version=v1.1.0" \
    -o /out/billas ./cmd/billas

FROM scratch
# CA certificate: wajib untuk HTTPS ke Tripay, Midtrans, Xendit, Duitku (§7).
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/billas /billas
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/billas"]
CMD ["serve"]
