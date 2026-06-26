# Etapa 1: Compilación en un entorno basado en Debian
FROM golang:1.26.1-bookworm AS builder

WORKDIR /app

# Copiar y descargar dependencias
COPY go.mod go.sum ./
RUN go mod download

# Copiar código fuente
COPY . .

# Compilar el binario optimizado para producción.
# Nota: Quitamos CGO_ENABLED=0 para permitirle a Go enlazarse de forma óptima a glibc si fuera necesario,
# u omitir símbolos de depuración (-ldflags="-s -w") para reducir el peso del binario.
RUN GOOS=linux GOARCH=amd64 go build -tags=sonic -ldflags="-s -w" -o main ./api/main.go

# Etapa 2: Imagen de ejecución (Paridad absoluta con el contenedor de Elixir)
FROM debian:trixie-20260505-slim AS final

WORKDIR /app

# Instalar certificados mínimos necesarios si tu API hace peticiones salientes
RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates \
  && rm -rf /var/lib/apt/lists/*

# Copiar el binario altamente optimizado desde la etapa builder
COPY --from=builder /app/main ./main

# Forzar a Gin a operar en modo de producción estricto (Desactiva logs de debug en consola)
ENV GIN_MODE=release

# Ejecutar bajo un usuario sin privilegios por consistencia de seguridad con Elixir
USER nobody

EXPOSE 3000

CMD ["./main"]