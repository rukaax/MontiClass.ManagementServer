package api

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed openapi.json
var openapiJSON []byte

//go:embed swaggerui
var swaggerAssets embed.FS

var swaggerHTTP http.Handler

func init() {
	sub, err := fs.Sub(swaggerAssets, "swaggerui")
	if err != nil {
		panic("swaggerui 资源加载失败: " + err.Error())
	}
	swaggerHTTP = http.FileServer(http.FS(sub))
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(openapiJSON)
}

// swaggerAssetsHandler 提供 swagger-ui 的 css/js，随二进制一起分发，不依赖 CDN
func (s *Server) swaggerAssetsHandler() http.Handler {
	return swaggerHTTP
}

func (s *Server) handleSwaggerUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(swaggerHTML))
}

const swaggerHTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>MontiClass API</title>
  <link rel="icon" href="/api/docs/assets/favicon-32x32.png">
  <link rel="stylesheet" href="/api/docs/assets/swagger-ui.css">
  <style>body{margin:0;background:#fafafa}.topbar{display:none}</style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="/api/docs/assets/swagger-ui-bundle.js"></script>
  <script>
    window.addEventListener('load', function () {
      window.ui = SwaggerUIBundle({
        url: '/api/openapi.json',
        dom_id: '#swagger-ui',
        deepLinking: true,
        persistAuthorization: true,
        presets: [SwaggerUIBundle.presets.apis],
        layout: 'BaseLayout'
      });
    });
  </script>
</body>
</html>`
