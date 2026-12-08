# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/seed-admin ./cmd/seed-admin \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/seed-demo ./cmd/seed-demo \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/vapid-keys ./cmd/vapid-keys

# Distroless has no shell, so create the upload directory here and copy it with the right owner.
# A named Docker volume mounted on it inherits this ownership.
RUN mkdir -p /data/uploads

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build --chown=nonroot:nonroot /data /data
COPY --from=build /out/api /out/migrate /out/seed-admin /out/seed-demo /out/vapid-keys /usr/local/bin/
USER nonroot:nonroot
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/api"]
