FROM golang:1.21-alpine AS builder

RUN apk add --no-cache gcc musl-dev sqlite-dev

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=1 GOOS=linux go build -o /code-wiki ./cmd/code-wiki

FROM alpine:3.19

RUN apk add --no-cache sqlite-libs ca-certificates

WORKDIR /root/

COPY --from=builder /code-wiki .

EXPOSE 8080

CMD ["./code-wiki", "server"]