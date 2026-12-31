// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE

package api

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func makeMP4Box(typ string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(out[0:4], uint32(len(out)))
	copy(out[4:8], typ)
	copy(out[8:], payload)
	return out
}

func buildSyntheticHEV1MP4(withHVCC bool) []byte {
	var entryPayload []byte
	// VisualSampleEntry fixed fields: 78 bytes
	fixed := make([]byte, 78)
	binary.BigEndian.PutUint16(fixed[6:8], 1) // data_reference_index
	entryPayload = append(entryPayload, fixed...)
	if withHVCC {
		entryPayload = append(entryPayload, makeMP4Box("hvcC", []byte{1, 2, 3, 4})...)
	}
	hev1Box := makeMP4Box("hev1", entryPayload)

	var stsdPayload []byte
	stsdHdr := make([]byte, 8)
	binary.BigEndian.PutUint32(stsdHdr[4:8], 1) // entry_count = 1
	stsdPayload = append(stsdPayload, stsdHdr...)
	stsdPayload = append(stsdPayload, hev1Box...)

	stsd := makeMP4Box("stsd", stsdPayload)
	stbl := makeMP4Box("stbl", stsd)
	minf := makeMP4Box("minf", stbl)
	mdia := makeMP4Box("mdia", minf)
	trak := makeMP4Box("trak", mdia)
	moov := makeMP4Box("moov", trak)

	var mp4 []byte
	mp4 = append(mp4, makeMP4Box("ftyp", []byte("isom\x00\x00\x02\x00isom"))...)
	mp4 = append(mp4, makeMP4Box("mdat", []byte("raw-media-data-hev1-untouched"))...)
	mp4 = append(mp4, moov...)
	return mp4
}

func TestWrapAppleHEVCPatchesOnlyStsdEntry(t *testing.T) {
	raw := buildSyntheticHEV1MP4(true)
	rs, patched := wrapAppleHEVC(bytes.NewReader(raw), int64(len(raw)))
	if !patched {
		t.Fatalf("expected hev1 with hvcC to be patched")
	}

	// Read 1 byte at a time to stress boundary overlap logic.
	var out []byte
	one := make([]byte, 1)
	for {
		n, err := rs.Read(one)
		if n > 0 {
			out = append(out, one[:n]...)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}

	if len(out) != len(raw) {
		t.Fatalf("length mismatch: got %d want %d", len(out), len(raw))
	}
	// mdat literal "hev1" must remain untouched!
	if !bytes.Contains(out, []byte("raw-media-data-hev1-untouched")) {
		t.Fatalf("mdat bytes were unexpectedly modified")
	}
	// stsd sample entry must now be hvc1!
	if !bytes.Contains(out, []byte("hvc1")) {
		t.Fatalf("expected hvc1 FourCC in patched output")
	}

	// Seek directly into the middle of the patched 4 bytes (offset + 2).
	hvc1Idx := bytes.Index(out, []byte("hvc1"))
	if _, err := rs.Seek(int64(hvc1Idx+2), io.SeekStart); err != nil {
		t.Fatal(err)
	}
	partial := make([]byte, 2)
	if _, err := io.ReadFull(rs, partial); err != nil {
		t.Fatal(err)
	}
	if string(partial) != "c1" {
		t.Fatalf("partial seek read got %q want %q", string(partial), "c1")
	}
}

func TestWrapAppleHEVCSkipsWithoutHVCC(t *testing.T) {
	raw := buildSyntheticHEV1MP4(false)
	_, patched := wrapAppleHEVC(bytes.NewReader(raw), int64(len(raw)))
	if patched {
		t.Fatalf("expected hev1 without hvcC not to be patched")
	}
}

func TestNeedsAppleHEVCCompat(t *testing.T) {
	reqCompat := httptest.NewRequest(http.MethodGet, "/api/v1/media/1/stream?compat=apple", nil)
	if !needsAppleHEVCCompat(reqCompat, ".mp4") {
		t.Fatal("expected compat=apple on .mp4 to enable patch")
	}
	reqDownload := httptest.NewRequest(http.MethodGet, "/api/v1/media/1/stream?compat=apple&download=1", nil)
	if needsAppleHEVCCompat(reqDownload, ".mp4") {
		t.Fatal("download=1 must never patch file bytes")
	}
	reqAppleUA := httptest.NewRequest(http.MethodGet, "/api/v1/media/1/stream", nil)
	reqAppleUA.Header.Set("User-Agent", "AppleCoreMedia/1.0.0.21E236 (iPhone; U; CPU OS 17_4 like Mac OS X)")
	if !needsAppleHEVCCompat(reqAppleUA, ".mp4") {
		t.Fatal("expected AppleCoreMedia User-Agent to enable patch")
	}
	reqChrome := httptest.NewRequest(http.MethodGet, "/api/v1/media/1/stream", nil)
	reqChrome.Header.Set("User-Agent", "Mozilla/5.0 Chrome/120.0.0.0 Safari/537.36")
	if needsAppleHEVCCompat(reqChrome, ".mp4") {
		t.Fatal("expected Chrome User-Agent not to trigger Apple patch")
	}
}
