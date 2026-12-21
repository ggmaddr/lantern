FROM golang:1.26 AS build
WORKDIR /src
RUN go install go.opentelemetry.io/collector/cmd/builder@v0.167.0
COPY . .
RUN CGO_ENABLED=0 builder --config builder-config.yaml

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /src/_build/otelcol-lantern /usr/local/bin/otelcol-lantern
COPY config/ /etc/otelcol-lantern/
ENTRYPOINT ["/usr/local/bin/otelcol-lantern"]
CMD ["--config=/etc/otelcol-lantern/gateway.yaml"]
