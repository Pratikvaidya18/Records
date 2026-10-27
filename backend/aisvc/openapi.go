// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package aisvc

import _ "embed"

// OpenAPI is the service's OpenAPI 3 description (served at
// /svc/ai/v1/openapi.json).
//
//go:embed openapi.json
var OpenAPI []byte
