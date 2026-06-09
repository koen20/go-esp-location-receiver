FROM golang:1.26 AS build

WORKDIR /app

COPY go.mod ./
RUN go mod download

COPY *.go ./

RUN CGO_ENABLED=0 GOOS=linux go build -o /go-esp-location-receiver

FROM alpine:latest AS run

ARG USERNAME=esp-location-receiver
ARG USER_UID=1001

# Create the user
RUN adduser -u $USER_UID -D $USERNAME

WORKDIR /app

RUN chown -R $USERNAME:$USERNAME /app 

COPY --from=build /go-esp-location-receiver /app/go-esp-location-receiver

USER $USERNAME

CMD ["/app/go-esp-location-receiver"]
