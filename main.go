// Employee Leave Request Management API
//
// A small REST API built with Go and Gin. Requests are kept in an
// in-memory slice, so data is lost when the server stops.
package main

import (
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

// setupRouter builds the Gin engine. It is separate from main() so tests can
// create an isolated router with a fresh store.
func setupRouter(store *LeaveStore) *gin.Engine {
	registerValidators()

	r := gin.Default()
	h := NewLeaveHandler(store)

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	leave := r.Group("/leave-requests")
	{
		leave.POST("", h.CreateLeaveRequest)
		leave.GET("", h.GetAllLeaveRequests)
		leave.GET("/:id", h.GetLeaveRequestByID)
		leave.GET("/status/:status", h.GetLeaveRequestsByStatus)
	}

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "route not found"})
	})

	return r
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	router := setupRouter(NewLeaveStore())

	log.Printf("Leave Request API listening on :%s", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
