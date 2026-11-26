FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /pricer ./cmd/pricer

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /pricer /pricer
ENV PRICER_ADDR=:8080 PRICER_DB=/data/pricer.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/pricer"]
