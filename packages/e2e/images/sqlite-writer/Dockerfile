# Test-only: keeps writing to a SQLite database so a backup runs against a live writer.
FROM alpine:3.24
RUN apk add --no-cache sqlite
USER 1000:1000
ENTRYPOINT ["sh", "-c", "while :; do sqlite3 -cmd '.timeout 5000' \"$1\" \"INSERT INTO items (name) VALUES ('live')\" || exit 1; done", "writer"]
