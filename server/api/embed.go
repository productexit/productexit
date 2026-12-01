// Package api embeds the OpenAPI contract so the server can serve it.
package api

import _ "embed"

// OpenAPISpec is the contents of openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPISpec []byte

// PublicOpenAPISpec describes the read-only partner API.
//
//go:embed public-openapi.yaml
var PublicOpenAPISpec []byte
