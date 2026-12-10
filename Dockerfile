# Build a static binary; templates are embedded, so it is the only artifact.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /leafnet .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /leafnet /leafnet
EXPOSE 8080
ENTRYPOINT ["/leafnet"]
