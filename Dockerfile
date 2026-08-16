# syntax=docker/dockerfile:1

FROM golang:1.26 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/fulfillment .

FROM scratch
COPY --from=builder /out/fulfillment /fulfillment
EXPOSE 58272
ENTRYPOINT ["/fulfillment"]
