# The server as one static binary. Build from the repository root.
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /umlaut ./cmd/umlaut

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /umlaut /umlaut
ENTRYPOINT ["/umlaut"]
