FROM golang:1.25-alpine AS build
WORKDIR /app
COPY . .
RUN go mod tidy && go mod verify
RUN CGO_ENABLED=0 go build -o /server .
FROM alpine:3.22
COPY --from=build /server /server
USER 65534
EXPOSE 8080
ENTRYPOINT ["/server"]
