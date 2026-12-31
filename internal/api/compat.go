// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"strconv"

	"github.com/1368129224/reelmark/internal/store"
)

func parseInt(s string) (int, error) { return strconv.Atoi(s) }

func storeBrowseParams(source, dir, q, filter, sortBy, order string, page, size int, keep bool) store.BrowseParams {
	return store.BrowseParams{SourceID: source, Dir: dir, Q: q, Filter: filter, Sort: sortBy, Order: order, Page: page, PageSize: size, KeepOrganized: keep}
}
