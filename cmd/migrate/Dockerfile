FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -mod=mod -trimpath -o /fruitbar-migrate ./cmd/migrate

FROM alpine:3.23
RUN adduser -D -u 10001 fruitbar
COPY --from=build /fruitbar-migrate /usr/local/bin/fruitbar-migrate
USER fruitbar
CMD ["fruitbar-migrate"]
