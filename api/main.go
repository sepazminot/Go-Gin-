package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

// Definir estructuras FUERA de main()
type User struct {
	ID       int32  `json:"id"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type PostUserRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Detalle struct {
	ID        int32   `json:"id"`
	FacturaID int32   `json:"factura_id"`
	Product   string  `json:"product"`
	Quantity  int32   `json:"quantity"`
	Price     float32 `json:"price"`
	Total     float32 `json:"total"`
}

type Factura struct {
	ID         int32   `json:"id"`
	NumFactura string  `json:"num_factura"`
	Customer   string  `json:"customer"`
	Employee   string  `json:"employee"`
	Detail     Detalle `json:"detail"`
}

type PostFacturaRequest struct {
	NumFactura string `json:"num_factura"`
	Customer   string `json:"customer"`
	Employee   string `json:"employee"`
	Detail     struct {
		Product  string  `json:"product"`
		Quantity int32   `json:"quantity"`
		Price    float32 `json:"price"`
		Total    float32 `json:"total"`
	} `json:"detail"`
}

type UpdateFacturaRequest struct {
	ID         int32  `json:"id"`
	NumFactura string `json:"num_factura"`
	Customer   string `json:"customer"`
	Employee   string `json:"employee"`
	Detail     struct {
		Product  string  `json:"product"`
		Quantity int32   `json:"quantity"`
		Price    float32 `json:"price"`
		Total    float32 `json:"total"`
	} `json:"detail"`
}

func main() {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		// Fallback para desarrollo local
		connStr = "user=postgres password=1234 dbname=userdb sslmode=disable"
	}
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Verificar conexión
	if err = db.Ping(); err != nil {
		log.Fatal("Error al conectar a la base de datos:", err)
	}

	r := gin.Default()

	// ---------------------- User (CORREGIDO)
	r.GET("/users/:id", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
			return
		}

		var user User
		err = db.QueryRow("SELECT id, email, password FROM users WHERE id = $1", id).
			Scan(&user.ID, &user.Email, &user.Password)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.JSON(http.StatusNotFound, gin.H{"error": "Usuario no encontrado"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			}
			return
		}

		c.JSON(http.StatusOK, user)
	})

	r.POST("/users", func(c *gin.Context) {
		var req PostUserRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos " + err.Error()})
			return
		}

		var id int32
		err = db.QueryRow("INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id",
			req.Email, req.Password).Scan(&id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al crear el usuario " + err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": id})
	})

	r.DELETE("/users/:id", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
			return
		}

		result, err := db.Exec("DELETE FROM users WHERE id = $1", id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al eliminar el usuario " + err.Error()})
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Usuario no encontrado"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": id, "message": "Usuario eliminado"})
	})

	r.PUT("/users/:id", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
			return
		}

		var req PostUserRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos " + err.Error()})
			return
		}

		result, err := db.Exec("UPDATE users SET email = $2, password = $3 WHERE id = $1",
			id, req.Email, req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar el usuario " + err.Error()})
			return
		}

		rowsAffected, _ := result.RowsAffected()
		if rowsAffected == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Usuario no encontrado"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": id, "message": "Usuario actualizado"})
	})

	// ---------------------- Factura (COMPLETO)
	r.GET("/facturas/:id", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
			return
		}

		var fac Factura
		var d Detalle

		err = db.QueryRow(`
			SELECT f.id, f.num_factura, f.customer, f.employee,
			       d.id, d.factura_id, d.product, d.quantity, d.price, d.total
			FROM facturas f
			INNER JOIN detalles d ON d.factura_id = f.id
			WHERE f.id = $1`, id).Scan(
			&fac.ID, &fac.NumFactura, &fac.Customer, &fac.Employee,
			&d.ID, &d.FacturaID, &d.Product, &d.Quantity, &d.Price, &d.Total,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				c.JSON(http.StatusNotFound, gin.H{"error": "Factura no encontrada"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al obtener factura: " + err.Error()})
			}
			return
		}

		fac.Detail = d
		c.JSON(http.StatusOK, fac)
	})

	r.POST("/facturas", func(c *gin.Context) {
		var req PostFacturaRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos: " + err.Error()})
			return
		}

		// Iniciar transacción
		tx, err := db.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al iniciar transacción"})
			return
		}
		defer tx.Rollback()

		// Insertar factura
		var facturaID int32
		err = tx.QueryRow(`
			INSERT INTO facturas (num_factura, customer, employee)
			VALUES ($1, $2, $3) RETURNING id`,
			req.NumFactura, req.Customer, req.Employee,
		).Scan(&facturaID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al insertar factura: " + err.Error()})
			return
		}

		// Insertar detalle
		var detalle Detalle
		err = tx.QueryRow(`
			INSERT INTO detalles (factura_id, product, quantity, price, total)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, factura_id, product, quantity, price, total`,
			facturaID, req.Detail.Product, req.Detail.Quantity, req.Detail.Price, req.Detail.Total,
		).Scan(&detalle.ID, &detalle.FacturaID, &detalle.Product, &detalle.Quantity, &detalle.Price, &detalle.Total)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al insertar detalle: " + err.Error()})
			return
		}

		// Commit transacción
		if err = tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al confirmar transacción"})
			return
		}

		factura := Factura{
			ID:         facturaID,
			NumFactura: req.NumFactura,
			Customer:   req.Customer,
			Employee:   req.Employee,
			Detail:     detalle,
		}
		c.JSON(http.StatusCreated, factura)
	})

	r.DELETE("/facturas/:id", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
			return
		}

		// Verificar si la factura existe primero
		var exists bool
		err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM facturas WHERE id = $1)", id).Scan(&exists)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al verificar factura"})
			return
		}

		if !exists {
			c.JSON(http.StatusNotFound, gin.H{"error": "Factura no encontrada"})
			return
		}

		// Eliminar factura (ON DELETE CASCADE eliminará el detalle automáticamente)
		_, err = db.Exec("DELETE FROM facturas WHERE id = $1", id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al eliminar factura: " + err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{"id": id, "message": "Factura eliminada"})
	})

	r.PUT("/facturas/:id", func(c *gin.Context) {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
			return
		}

		var req UpdateFacturaRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Datos inválidos: " + err.Error()})
			return
		}

		// Verificar si la factura existe
		var exists bool
		err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM facturas WHERE id = $1)", id).Scan(&exists)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al verificar factura"})
			return
		}

		if !exists {
			c.JSON(http.StatusNotFound, gin.H{"error": "Factura no encontrada"})
			return
		}

		// Iniciar transacción
		tx, err := db.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al iniciar transacción"})
			return
		}
		defer tx.Rollback()

		// Actualizar factura
		_, err = tx.Exec(`
			UPDATE facturas 
			SET num_factura = $2, customer = $3, employee = $4 
			WHERE id = $1`,
			id, req.NumFactura, req.Customer, req.Employee,
		)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar factura: " + err.Error()})
			return
		}

		// Actualizar detalle
		var detalle Detalle
		err = tx.QueryRow(`
			UPDATE detalles 
			SET product = $2, quantity = $3, price = $4, total = $5
			WHERE factura_id = $1 
			RETURNING id, factura_id, product, quantity, price, total`,
			id, req.Detail.Product, req.Detail.Quantity, req.Detail.Price, req.Detail.Total,
		).Scan(&detalle.ID, &detalle.FacturaID, &detalle.Product, &detalle.Quantity, &detalle.Price, &detalle.Total)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al actualizar detalle: " + err.Error()})
			return
		}

		// Commit transacción
		if err = tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Error al confirmar transacción"})
			return
		}

		factura := Factura{
			ID:         int32(id),
			NumFactura: req.NumFactura,
			Customer:   req.Customer,
			Employee:   req.Employee,
			Detail:     detalle,
		}
		c.JSON(http.StatusOK, factura)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	log.Printf("Servidor corriendo en puerto %s", port)
	r.Run(":" + port)
}
