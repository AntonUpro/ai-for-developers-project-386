# Сборка фронтенда (SDK уже сгенерирован и закоммичен в frontend/src/api)
FROM node:24.16.0-slim AS frontend
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

# Сборка Go-бинаря (сгенерированный backend/internal/api/api.gen.go закоммичен)
FROM golang:1.26.8 AS backend
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o /server ./cmd/server

# Рантайм: один контейнер, Go отдаёт и API (/api), и статику фронтенда.
# PostgreSQL ставится внутрь образа: если DATABASE_URL не задан, entrypoint
# поднимает локальную базу. Так контейнер работает без отдельного сервиса БД.
FROM alpine:3.21
RUN apk add --no-cache postgresql17 postgresql17-client \
    && adduser -D -H app \
    && mkdir -p /var/lib/postgresql/data \
    && chown -R app:app /var/lib/postgresql
COPY --from=backend /server /server
COPY --from=frontend /app/frontend/dist /static
COPY docker/entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
ENV PORT=8080 \
    STATIC_DIR=/static \
    PGDATA=/var/lib/postgresql/data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/api/health || exit 1
USER app
ENTRYPOINT ["/entrypoint.sh"]
