FROM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS builder
ARG VERSION=dev
WORKDIR /src
COPY go.mod .
COPY solver/ solver/
COPY api/ api/
RUN CGO_ENABLED=0 go build -ldflags="-s -w -X main.version=${VERSION}" -o /wordle-solver-api ./api

FROM alpine:3.25@sha256:5cae533270ab7301a6d13ec3c452b0c9e5b5072dd042cd66a03b3d870b7ee0f1
ENV WORDLIST=/usr/share/dict/american-english
RUN apk add --no-cache words
COPY --from=builder /wordle-solver-api /wordle-solver-api
EXPOSE 8080
ENTRYPOINT ["/wordle-solver-api"]
