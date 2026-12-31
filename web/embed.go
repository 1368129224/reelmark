// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package webassets

import "embed"

// FS embeds the standalone static Web frontend so the single binary can serve it
// out of the box when neither -api-only nor -web-dir is set.
//
//go:embed *.html static/*
var FS embed.FS
