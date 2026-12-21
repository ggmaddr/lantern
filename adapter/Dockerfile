FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/lantern-adapter ./cmd/lantern-adapter

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/lantern-adapter /usr/local/bin/lantern-adapter
ENTRYPOINT ["/usr/local/bin/lantern-adapter"]
