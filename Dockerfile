FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/alert-engine .

FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata && mkdir -p /data
COPY --from=build /out/alert-engine /usr/local/bin/alert-engine
ENV DATA_FILE=/data/alerts.db
ENTRYPOINT ["alert-engine", "keep"]
