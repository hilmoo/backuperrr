# Test-only: keeps writing to a SQLite database so a backup runs against a live writer.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
RUN apk add --no-cache sqlite
USER 1000:1000
ENTRYPOINT ["sh", "-c", "while :; do sqlite3 -cmd '.timeout 5000' \"$1\" \"INSERT INTO items (name) VALUES ('live')\" || exit 1; done", "writer"]
