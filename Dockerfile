FROM golang:1.26 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -a -ldflags "-extldflags '-static'" -o handler .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=builder --chmod=555 /app/handler .
USER 65534:65534
ENTRYPOINT [ "./handler" ]
