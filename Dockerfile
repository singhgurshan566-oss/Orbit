FROM golang:1.24-bookworm AS build
RUN apt-get update && apt-get install -y --no-install-recommends libsqlite3-dev
WORKDIR /src
COPY . .
RUN go build -o /orbit .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends libsqlite3-0 ca-certificates && rm -rf /var/lib/apt/lists/* && useradd -r orbit && mkdir /data && chown orbit /data
COPY --from=build /orbit /usr/local/bin/orbit
USER orbit
ENV ORBIT_DB=/data/orbit.db PORT=8080
VOLUME /data
EXPOSE 8080
CMD ["orbit"]
