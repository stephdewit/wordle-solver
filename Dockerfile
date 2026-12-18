FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder
ARG VERSION=dev
WORKDIR /src
COPY go.mod .
COPY solver/ solver/
COPY api/ api/
RUN CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=${VERSION}" -o /wordle-solver-api ./api

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
ENV WORDLIST=/usr/share/dict/american-english
RUN apk add --no-cache words
COPY --from=builder /wordle-solver-api /wordle-solver-api
EXPOSE 8080
ENTRYPOINT ["/wordle-solver-api"]
