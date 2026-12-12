// Package page serves the trader's workspace from the engine binary.
package page

import (
	"embed"
	"net/http"
	"path"

	"github.com/gin-gonic/gin"
)

//go:embed static
var assets embed.FS

// Register serves only individual assets, without a directory listing.
func Register(router gin.IRouter) {
	router.GET("/", serve)
	router.GET("/static/*file", serve)
}

func serve(c *gin.Context) {
	file := c.Param("file")
	if file == "" {
		file = "/index.html"
	}
	c.Header("Cache-Control", "no-cache")
	data, err := assets.ReadFile("static" + file)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	// Explicit types also work on hosts with no system MIME database.
	var contentType string
	switch path.Ext(file) {
	case ".html":
		contentType = "text/html"
	case ".css":
		contentType = "text/css"
	case ".js":
		contentType = "text/javascript"
	default:
		c.Status(http.StatusNotFound)
		return
	}
	c.Data(http.StatusOK, contentType+"; charset=utf-8", data)
}
