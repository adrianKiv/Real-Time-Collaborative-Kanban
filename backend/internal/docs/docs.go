// Package docs serves the OpenAPI description of the API plus a small Swagger
// UI page. The spec is embedded so the binary stays self-contained (no file
// paths to configure on the server).
package docs

import (
	_ "embed"
	"net/http"

	"github.com/gin-gonic/gin"
)

//go:embed openapi.yaml
var spec []byte

// Spec serves the raw OpenAPI document.
func Spec(c *gin.Context) {
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", spec)
}

// UI renders Swagger UI from a CDN against the embedded spec. It is meant for
// demos and defence sessions, not as a production-facing surface.
func UI(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(swaggerHTML))
}

const swaggerHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>Kiv Kanban API</title>
    <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
    <style>
      body { margin: 0; background: #0f1420; }
      .topbar { display: none; }
      #swagger { min-height: 100vh; }
    </style>
  </head>
  <body>
    <div id="swagger"></div>
    <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js" crossorigin></script>
    <script>
      window.addEventListener('load', function () {
        window.ui = SwaggerUIBundle({
          url: '/docs/openapi.yaml',
          dom_id: '#swagger',
          docExpansion: 'list',
          defaultModelsExpandDepth: 0,
          tryItOutEnabled: true,
        })
      })
    </script>
  </body>
</html>
`
