# Etapa de compilación
FROM golang:1.26.1-alpine AS builder

WORKDIR /app

# Copiar archivos de dependencias
COPY go.mod go.sum ./
RUN go mod download

# Copiar el código fuente
COPY . .

# Compilar el binario optimizado
RUN CGO_ENABLED=0 GOOS=linux go build -o main ./api/main.go

# Etapa final (Imagen de ejecución)
FROM alpine:latest

WORKDIR /root/

# Copiar el binario desde la etapa de compilación
COPY --from=builder /app/main .

# Exponer el puerto
EXPOSE 3000

# Comando para ejecutar
CMD ["./main"]