// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

var hvc1FourCC = [4]byte{'h', 'v', 'c', '1'}

const (
	maxMP4BoxesScanned  = 4096
	maxHEV1CacheEntries = 2048
)

var (
	hev1CacheMu sync.RWMutex
	hev1Cache   = map[string][]int64{}
)

func lookupCachedHEV1Offsets(cacheKey string) ([]int64, bool) {
	if cacheKey == "" {
		return nil, false
	}
	hev1CacheMu.RLock()
	offs, ok := hev1Cache[cacheKey]
	hev1CacheMu.RUnlock()
	return offs, ok
}

func storeCachedHEV1Offsets(cacheKey string, offs []int64) {
	if cacheKey == "" {
		return
	}
	hev1CacheMu.Lock()
	if len(hev1Cache) >= maxHEV1CacheEntries {
		// Simple bounded reset when full; scanning a few headers again costs <1ms.
		clear(hev1Cache)
	}
	hev1Cache[cacheKey] = offs
	hev1CacheMu.Unlock()
}

func makeHEV1CacheKey(absPath string, size, mtimeNS int64) string {
	return fmt.Sprintf("%s|%d|%d", absPath, size, mtimeNS)
}

// needsAppleHEVCCompat reports whether the request comes from an Apple/AVFoundation client
// (or explicitly asks for compat=apple) for an MP4/MOV stream where AVPlayer rejects hev1 tags.
func needsAppleHEVCCompat(r *http.Request, ext string) bool {
	if r.URL.Query().Get("download") == "1" {
		return false
	}
	switch strings.ToLower(ext) {
	case ".mp4", ".m4v", ".mov":
	default:
		return false
	}
	if strings.EqualFold(r.URL.Query().Get("compat"), "apple") {
		return true
	}
	ua := r.Header.Get("User-Agent")
	if strings.Contains(ua, "AppleCoreMedia") ||
		strings.Contains(ua, "Reelmark-iOS") ||
		strings.Contains(ua, "iPhone") ||
		strings.Contains(ua, "iPad") {
		return true
	}
	if strings.Contains(ua, "Safari") && !strings.Contains(ua, "Chrome") && !strings.Contains(ua, "Chromium") && !strings.Contains(ua, "Android") {
		return true
	}
	return false
}

// wrapAppleHEVC inspects only MP4 container boxes (skipping mdat) to find any hev1 sample entries
// with an hvcC configuration box, returning a zero-copy ReadSeeker that presents them as hvc1.
func wrapAppleHEVC(rs io.ReadSeeker, size int64) (io.ReadSeeker, bool) {
	return wrapAppleHEVCCached(rs, size, "")
}

func wrapAppleHEVCCached(rs io.ReadSeeker, size int64, cacheKey string) (io.ReadSeeker, bool) {
	if size < 32 {
		return rs, false
	}
	offsets, hit := lookupCachedHEV1Offsets(cacheKey)
	if !hit {
		offsets = findHEV1PatchOffsets(rs, size)
		_, _ = rs.Seek(0, io.SeekStart)
		storeCachedHEV1Offsets(cacheKey, offsets)
	}
	if len(offsets) == 0 {
		return rs, false
	}
	return &patchedReadSeeker{
		rs:      rs,
		offsets: offsets,
	}, true
}

func findHEV1PatchOffsets(rs io.ReadSeeker, size int64) []int64 {
	var out []int64
	visited := 0
	scanMP4Boxes(rs, 0, size, 0, &visited, &out)
	return out
}

func readBoxHeader(rs io.ReadSeeker, pos, parentEnd int64) (boxType string, payloadStart, boxEnd int64, ok bool) {
	if pos+8 > parentEnd {
		return "", 0, 0, false
	}
	if _, err := rs.Seek(pos, io.SeekStart); err != nil {
		return "", 0, 0, false
	}
	var hdr [16]byte
	if _, err := io.ReadFull(rs, hdr[:8]); err != nil {
		return "", 0, 0, false
	}
	sz32 := binary.BigEndian.Uint32(hdr[0:4])
	typ := string(hdr[4:8])
	switch sz32 {
	case 0:
		return typ, pos + 8, parentEnd, true
	case 1:
		if pos+16 > parentEnd {
			return "", 0, 0, false
		}
		if _, err := io.ReadFull(rs, hdr[8:16]); err != nil {
			return "", 0, 0, false
		}
		sz64 := binary.BigEndian.Uint64(hdr[8:16])
		if sz64 < 16 || sz64 > uint64(parentEnd-pos) {
			return "", 0, 0, false
		}
		return typ, pos + 16, pos + int64(sz64), true
	default:
		if int64(sz32) < 8 || pos+int64(sz32) > parentEnd {
			return "", 0, 0, false
		}
		return typ, pos + 8, pos + int64(sz32), true
	}
}

func scanMP4Boxes(rs io.ReadSeeker, start, end int64, depth int, visited *int, out *[]int64) {
	if depth > 8 || *visited >= maxMP4BoxesScanned {
		return
	}
	pos := start
	for pos+8 <= end && *visited < maxMP4BoxesScanned {
		*visited++
		typ, payloadStart, boxEnd, ok := readBoxHeader(rs, pos, end)
		if !ok || boxEnd <= pos {
			break
		}
		switch typ {
		case "moov", "trak", "mdia", "minf", "stbl":
			scanMP4Boxes(rs, payloadStart, boxEnd, depth+1, visited, out)
		case "stsd":
			scanSTSD(rs, payloadStart, boxEnd, visited, out)
		}
		pos = boxEnd
	}
}

func scanSTSD(rs io.ReadSeeker, payloadStart, boxEnd int64, visited *int, out *[]int64) {
	if payloadStart+8 > boxEnd {
		return
	}
	if _, err := rs.Seek(payloadStart, io.SeekStart); err != nil {
		return
	}
	var hdr [8]byte
	if _, err := io.ReadFull(rs, hdr[:]); err != nil {
		return
	}
	entryCount := binary.BigEndian.Uint32(hdr[4:8])
	pos := payloadStart + 8
	for i := uint32(0); i < entryCount && pos+8 <= boxEnd && *visited < maxMP4BoxesScanned; i++ {
		*visited++
		typ, entryPayload, entryEnd, ok := readBoxHeader(rs, pos, boxEnd)
		if !ok || entryEnd <= pos {
			break
		}
		if typ == "hev1" && entryPayload+78 <= entryEnd && hasChildBox(rs, entryPayload+78, entryEnd, "hvcC", visited) {
			*out = append(*out, pos+4)
		}
		pos = entryEnd
	}
}

func hasChildBox(rs io.ReadSeeker, start, end int64, target string, visited *int) bool {
	pos := start
	for pos+8 <= end && *visited < maxMP4BoxesScanned {
		*visited++
		typ, _, boxEnd, ok := readBoxHeader(rs, pos, end)
		if !ok || boxEnd <= pos {
			break
		}
		if typ == target {
			return true
		}
		pos = boxEnd
	}
	return false
}

type patchedReadSeeker struct {
	rs      io.ReadSeeker
	pos     int64
	offsets []int64
}

func (p *patchedReadSeeker) Seek(offset int64, whence int) (int64, error) {
	next, err := p.rs.Seek(offset, whence)
	if err == nil {
		p.pos = next
	}
	return next, err
}

func (p *patchedReadSeeker) Read(buf []byte) (int, error) {
	start := p.pos
	n, err := p.rs.Read(buf)
	if n > 0 {
		end := start + int64(n)
		for _, off := range p.offsets {
			patchEnd := off + 4
			if patchEnd <= start || off >= end {
				continue
			}
			ovStart := max(start, off)
			ovEnd := min(end, patchEnd)
			for cur := ovStart; cur < ovEnd; cur++ {
				buf[cur-start] = hvc1FourCC[cur-off]
			}
		}
		p.pos = end
	}
	return n, err
}
