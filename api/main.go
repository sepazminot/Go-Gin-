package main

import (
	"database/sql"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Estructuras de datos alineadas con los tipos de JavaScript
type User struct {
	ID       int32  `json:"id"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Detalle struct {
	ID        int32   `json:"id"`
	FacturaID int32   `json:"factura_id"`
	Product   string  `json:"product"`
	Quantity  int32   `json:"quantity"`
	Price     float64 `json:"price"` // float64 para igualar la precisión de JS
	Total     float64 `json:"total"`
}

type Factura struct {
	ID         int32   `json:"id"`
	NumFactura string  `json:"num_factura"`
	Customer   string  `json:"customer"`
	Employee   string  `json:"employee"`
	Detail     Detalle `json:"detail"`
}

func main() {
	// Configuración de producción para Gin (Desactiva logs por petición e I/O bloqueante)
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	// Conexión a la Base de Datos
	dbURL := os.Getenv("DATABASE_URL")
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		panic(err)
	}
	defer db.Close()

	// Pool equilibrado exactamente a 20 conexiones (Igual que Express y Phoenix)
	db.SetMaxOpenConns(20)                  // Límite máximo de conexiones activas (Igual a Express y Phoenix)
	db.SetMaxIdleConns(20)                  // Mantenerlas abiertas en reposo para evitar crear sockets constantemente
	db.SetConnMaxIdleTime(5 * time.Minute)  // Sincronizado exactamente con idleTimeoutMillis de Express (300000 ms)
	db.SetConnMaxLifetime(30 * time.Minute) // Un tiempo de vida largo (ej. 30 min) para mitigar la rotación destructiva bajo estrés

	// Verificar la salud de la conexión antes de levantar el servidor
	if err := db.Ping(); err != nil {
		panic("No se pudo conectar a la base de datos: " + err.Error())
	}
	// ==================== USUARIOS ====================

	// GET - Obtener usuario
	r.GET("/users/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))
		var user User

		err := db.QueryRow("SELECT id, email, password FROM users WHERE id = $1", id).
			Scan(&user.ID, &user.Email, &user.Password)

		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Usuario no encontrado"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener usuario"})
			return
		}

		c.JSON(http.StatusOK, user)
	})

	// POST - Crear usuario
	r.POST("/users", func(c *gin.Context) {
		var req User
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos"})
			return
		}

		var newUser User
		err := db.QueryRow("INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id, email, password", req.Email, req.Password).
			Scan(&newUser.ID, &newUser.Email, &newUser.Password)

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al crear usuario"})
			return
		}

		c.JSON(http.StatusCreated, newUser)
	})

	// PUT - Actualizar usuario (Payload completo directo, igual que Express)
	r.PUT("/users/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))
		var req User
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos"})
			return
		}

		var updatedUser User
		err := db.QueryRow("UPDATE users SET email = $1, password = $2 WHERE id = $3 RETURNING id, email, password", req.Email, req.Password, id).
			Scan(&updatedUser.ID, &updatedUser.Email, &updatedUser.Password)

		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Usuario no encontrado"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar usuario"})
			return
		}

		c.JSON(http.StatusOK, updatedUser)
	})

	// DELETE - Eliminar usuario
	r.DELETE("/users/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))

		result, err := db.Exec("DELETE FROM users WHERE id = $1", id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al eliminar usuario"})
			return
		}

		rows, _ := result.RowsAffected()
		if rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Usuario no encontrado"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Usuario eliminado"})
	})

	// ==================== FACTURAS (MAESTRO-DETALLE) ====================

	// GET - Obtener factura con su único detalle
	r.GET("/facturas/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))
		var f Factura

		query := `
			SELECT f.id, f.num_factura, f.customer, f.employee,
			       d.id, d.product, d.quantity, d.price, d.total
			FROM facturas f
			INNER JOIN detalles d ON d.factura_id = f.id
			WHERE f.id = $1`

		err := db.QueryRow(query, id).Scan(
			&f.ID, &f.NumFactura, &f.Customer, &f.Employee,
			&f.Detail.ID, &f.Detail.Product, &f.Detail.Quantity, &f.Detail.Price, &f.Detail.Total,
		)

		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Factura no encontrada"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener factura"})
			return
		}

		f.Detail.FacturaID = f.ID
		c.JSON(http.StatusOK, f)
	})

	// POST - Crear Factura y Detalle (Transaccional)
	r.POST("/facturas", func(c *gin.Context) {
		var req Factura
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos"})
			return
		}

		tx, err := db.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al iniciar transacción"})
			return
		}
		defer tx.Rollback() // Se ejecuta si ocurre un error antes del Commit

		// 1. Insertar Maestro
		var facturaID int32
		err = tx.QueryRow("INSERT INTO facturas (num_factura, customer, employee) VALUES ($1, $2, $3) RETURNING id",
			req.NumFactura, req.Customer, req.Employee).Scan(&facturaID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al crear la factura transaccional"})
			return
		}

		// 2. Insertar Detalle único
		var detalleID int32
		err = tx.QueryRow("INSERT INTO detalles (factura_id, product, quantity, price, total) VALUES ($1, $2, $3, $4, $5) RETURNING id",
			facturaID, req.Detail.Product, req.Detail.Quantity, req.Detail.Price, req.Detail.Total).Scan(&detalleID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al crear la factura transaccional"})
			return
		}

		if err = tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al confirmar transacción"})
			return
		}

		// Estructurar respuesta idéntica a Express
		req.ID = facturaID
		req.Detail.ID = detalleID
		req.Detail.FacturaID = facturaID
		c.JSON(http.StatusCreated, req)
	})

	// PUT - Actualizar Factura y Detalle (Transaccional)
	r.PUT("/facturas/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))
		var req Factura
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos"})
			return
		}

		tx, err := db.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al iniciar transacción"})
			return
		}
		defer tx.Rollback()

		// 1. Actualizar Maestro
		result, err := tx.Exec("UPDATE facturas SET num_factura = $1, customer = $2, employee = $3 WHERE id = $4",
			req.NumFactura, req.Customer, req.Employee, id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar la factura"})
			return
		}

		rows, _ := result.RowsAffected()
		if rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Factura no encontrada"})
			return
		}

		// 2. Actualizar Detalle único (Obteniendo el ID en el mismo viaje usando RETURNING)
		var detalleID int32
		err = tx.QueryRow(`
			UPDATE detalles 
			SET product = $1, quantity = $2, price = $3, total = $4 
			WHERE factura_id = $5 
			RETURNING id`,
			req.Detail.Product, req.Detail.Quantity, req.Detail.Price, req.Detail.Total, id).Scan(&detalleID)

		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Detalle no encontrado"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar la factura"})
			return
		}

		if err = tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al confirmar transacción"})
			return
		}

		req.ID = int32(id)
		req.Detail.ID = detalleID
		req.Detail.FacturaID = int32(id)
		c.JSON(http.StatusOK, req)
	})

	// DELETE - Eliminar factura (En cascada por BD)
	r.DELETE("/facturas/:id", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Param("id"))

		result, err := db.Exec("DELETE FROM facturas WHERE id = $1", id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al eliminar la factura"})
			return
		}

		rows, _ := result.RowsAffected()
		if rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Factura no encontrada"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Factura eliminada correctamente"})
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	r.Run("0.0.0.0:" + port)
}
