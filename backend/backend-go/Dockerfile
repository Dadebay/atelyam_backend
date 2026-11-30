FROM golang:1.27.3-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /atelyam-api ./cmd/api

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -H atelyam
USER atelyam
COPY --from=build /atelyam-api /usr/local/bin/atelyam-api
EXPOSE 8080
CMD ["atelyam-api"]
