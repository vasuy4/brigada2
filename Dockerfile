FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY app/ app/
COPY db/ db/
RUN CGO_ENABLED=0 go build -trimpath -o /out/brigada2 .

FROM postgres:18.7
WORKDIR /opt/brigada2
COPY --from=build /out/brigada2 /usr/local/bin/brigada2
COPY db/sql/ db/sql/
USER postgres
ENTRYPOINT ["brigada2"]
