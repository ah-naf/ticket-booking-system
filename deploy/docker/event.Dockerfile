FROM golang:1.22 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /event ./services/event/cmd

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /event /event
EXPOSE 8081
ENTRYPOINT ["/event"]
