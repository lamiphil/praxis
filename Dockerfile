# The React app is type-checked and built here, then embedded; Node never ships.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build -- --outDir /out/app --emptyOutDir

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /out/app ./static/app
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/praxis . \
    && mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=build /out/praxis /app/praxis
COPY seed.json /app/seed.json
COPY --from=build --chown=65532:65532 /out/data /data
ENV PRAXIS_ADDR=0.0.0.0:8080 \
    PRAXIS_DB=/data/praxis.db \
    PRAXIS_SEED_FILE=/app/seed.json
EXPOSE 8080
VOLUME /data
USER nonroot:nonroot
ENTRYPOINT ["/app/praxis"]
