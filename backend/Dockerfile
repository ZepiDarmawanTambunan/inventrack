# Backend InvenTrack — build multi-tahap (Gin + GORM, MySQL utama).
# CGO diaktifkan karena driver SQLite GORM membutuhkannya untuk tes;
# jalur deployment adalah MySQL.
FROM golang:1.25-alpine AS build
RUN apk add --no-cache gcc musl-dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 go build -o /out/inventrack-api ./cmd/server \
 && CGO_ENABLED=1 go build -o /out/inventrack-migrate ./cmd/migrate \
 && CGO_ENABLED=1 go build -o /out/inventrack-seed ./cmd/seed

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /out/inventrack-api /out/inventrack-migrate /out/inventrack-seed ./
EXPOSE 8080
CMD ["./inventrack-api"]
