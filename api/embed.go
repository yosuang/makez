// Package api embeds the OpenAPI 3.0.3 specification and drives Echo v5 server generation.
package api

import _ "embed"

//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml openapi.yaml

// OpenAPISpec contains the embedded OpenAPI 3.0.3 YAML specification for Makez API.
//
//go:embed openapi.yaml
var OpenAPISpec []byte
