# syntax=docker/dockerfile:1

# Keep in step with the toolchain line in go.mod (a test in internal/config checks).
FROM golang:1.26.12-alpine AS base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

# Dev: live reload with air (source is bind-mounted by docker-compose.dev.yml).
FROM base AS dev
RUN go install github.com/air-verse/air@latest
CMD ["air", "-c", ".air.toml"]

FROM base AS build
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server
# Local-driver directories, so a new volume mounted at /data starts out writable.
# STORAGE_DRIVER=s3 does not use them.
RUN mkdir -p /out/data/avatars /out/data/dataroom

FROM gcr.io/distroless/static-debian12:nonroot AS prod
COPY --from=build /out/server /server
COPY --from=build --chown=nonroot:nonroot /out/data /data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
