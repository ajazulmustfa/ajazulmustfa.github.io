FROM golang:1.25-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN CGO_ENABLED=0 go build -mod=readonly -o /server .
FROM alpine:3.22
COPY --from=build /server /server
USER 65534
EXPOSE 8080
ENTRYPOINT ["/server"]
