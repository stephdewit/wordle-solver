FROM golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS builder
ARG VERSION=dev
WORKDIR /src
COPY go.mod .
COPY solver/ solver/
COPY api/ api/
RUN CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=${VERSION}" -o /wordle-solver-api ./api

FROM alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
ENV WORDLIST=/usr/share/dict/american-english
RUN apk add --no-cache words
COPY --from=builder /wordle-solver-api /wordle-solver-api
EXPOSE 8080
ENTRYPOINT ["/wordle-solver-api"]
