# boxify companion: docker build -f deploy/companion/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/boxify-companion ./cmd/boxify-companion

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/boxify-companion /boxify-companion
USER nonroot:nonroot
VOLUME /data
EXPOSE 8090
HEALTHCHECK --interval=60s --timeout=5s CMD ["/boxify-companion", "healthcheck"]
ENTRYPOINT ["/boxify-companion"]
