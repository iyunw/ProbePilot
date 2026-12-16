FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY web/live.html web/live.html
RUN CGO_ENABLED=0 go build -buildvcs=false -o /app .
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates iputils-ping && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /app /usr/local/bin/probepilot
USER 65534
ENTRYPOINT ["probepilot"]

