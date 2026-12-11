# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS builder

WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/first-blood ./cmd/first-blood

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/first-blood /first-blood

EXPOSE 8080
USER nonroot:nonroot

ENTRYPOINT ["/first-blood"]
