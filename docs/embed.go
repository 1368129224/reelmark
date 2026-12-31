// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package docs

import _ "embed"

// OpenAPI is the canonical OpenAPI 3.0.3 contract served at GET /api/openapi.yaml.
//
//go:embed openapi.yaml
var OpenAPI []byte
