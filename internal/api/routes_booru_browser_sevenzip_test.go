package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"strings"
	"testing"
)

// This tiny unencrypted 7z fixture is t0.7z from bodgit/sevenzip
// (BSD-3-Clause). It contains non-media test files and exercises real header
// parsing instead of accepting arbitrary magic bytes.
func TestBooruSevenZipRealArchiveIndex(t *testing.T) {
	const fixture = "N3q8ryccAASgR6WICAAAAAAAAABmAAAAAAAAAN2R8/FiYXIKZm9vCgEEBgACCQQEAAcLAgABAQABAQAMBAQACAoB6bOiBKhlMn4AAAUCGQUAAAAAABERAGIAYQByAAAAZgBvAG8AAAAZAgAAFBIBAACFM3PyY9YBAFgCcvJj1gEVCgEAIICkgSCApIEAAA=="
	data, err := base64.StdEncoding.DecodeString(fixture)
	if err != nil {
		t.Fatal(err)
	}
	listing, reader, err := indexBooruSevenZipWithLimit(data, 256<<20)
	if err != nil || reader == nil || len(reader.File) == 0 || len(listing.Files) != 0 {
		t.Fatalf("valid 7z fixture could not be indexed safely: %+v %v", listing, err)
	}
	rc, err := reader.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.ReadAll(io.LimitReader(rc, 1024))
	closeErr := rc.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("valid 7z entry could not be decoded: %v %v", err, closeErr)
	}
}

func TestBooruSevenZipEntryNamesDenyTraversalAndUnsafeFiles(t *testing.T) {
	for _, name := range []string{"chapter/001.png", "images/002.WEBP", "video/clip.mp4"} {
		if !validBooruSevenZipName(name) {
			t.Fatalf("safe 7z member rejected: %q", name)
		}
	}
	for _, name := range []string{"../escape.png", "/absolute.png", "one/../two.jpg", "a\\b.png",
		"drive:C.png", "script.svg", "notes.txt", "nested.7z", "link.zip", "two\x00.png", "a//b.png"} {
		if validBooruSevenZipName(name) {
			t.Fatalf("unsafe 7z member accepted: %q", name)
		}
	}
}

func TestBooruSevenZipRejectsWrongMagicOrHeaderBounds(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("<html>"), bytes.Repeat([]byte{0}, 32)} {
		if _, _, err := indexBooruSevenZipWithLimit(data, 256<<20); err == nil {
			t.Fatal("invalid input accepted as 7z archive")
		}
	}
	for _, format := range []string{"7z", "zip", "cbz", "rar", "cbr"} {
		if !supportedBooruArchiveFormat(format) {
			t.Fatalf("supported archive format omitted: %s", format)
		}
	}
	if supportedBooruArchiveFormat("arj") {
		t.Fatal("ARJ incorrectly accepted")
	}
	_, _, err := openBooruArchiveEntriesWithLimit([]byte("archive"), "arj", 256<<20)
	if err == nil || !strings.Contains(err.Error(), "unsupported archive") {
		t.Fatalf("unsupported archive not rejected: %v", err)
	}
}

func TestBooruSevenZipMediaReadNeverServesForgedContent(t *testing.T) {
	selected := booruArchiveFile{Index: 0, Name: "image.png", Bytes: 13, Format: "png"}
	_, _, err := readBooruArchiveStreamWithLimit(context.Background(), func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("<html>malware")), nil
	}, selected, 128)
	if err == nil || !strings.Contains(err.Error(), "valid supported image") {
		t.Fatalf("forged media content was accepted: %v", err)
	}
}

// A solid 7z can hide a large, highly compressible entry in front of a tiny
// image. The padding is skipped from the listing but would still be decoded
// when the image is opened, so the archive must be rejected up front.
func TestBooruSevenZipCapsSkippedEntriesInSolidFolder(t *testing.T) {
	// pad.txt: 8 MiB of zeros, then a.png (10 bytes), solid, about 1.5 KiB.
	const fixture = "N3q8ryccAATtfXiwfwUAAAAAAAAhAAAAAAAAAH9onrr/96QBdl0ARJQFxHon9vfu92irJRTjTxCRCOa8s0757LykZQ95cOtkhn5uwMwcnkiVoYFdQsp+NZZwvnQa050YVN+MO5N9Tia6Uz+7FXLYgHGb9lCSZTFCZFB/g48Z+4hqM/By9qjOVcgOAZqLHgo+FYCYqoDLKmzftTvwxL0uX6oPPktmQpATDv8Qk/hxeFn4C83/lShGD6n8fN77mjAuVsCPhfODgcBlxCVT+PWRNjEFpbDub8FwTUcM0ZERqq1gHbrOsScYXFmG6WZSWL7pdqxZ5OVbBQj5x9qt/PtSK3TNHlsgQvndUz34KWQJO4DLKmzftTvwxL0uX6oPPktmQpATDv8Qk/hxeFn4C83/lShGD6n8fN77mjAuVsCPhfODgcBlxCVT+PWRNjEFpbDub8FwTUcM0ZERqq1gHbrOsScYXFmG6WZSWL7pdqxZ5OVbBQj5x9qt/PtSK3TNHlsgQvndUz34KWQJO4DLKmzftTvwxL0uX6oPPhmHgyKf95kBKwDsc1On/b6ufDEan7eNMW5wnqcjX+woy4XRlZiKfiqR8id19xnABphNmP3Yr9WQD8QlU/j1kTYxBaWw7m/BcE1HDNGREaqtYB26zrEnGFxZhulmUli+6XasWeTlWwUI+cfarfz7Uit0zR5bIEL53VM9+ClkCTuAyyps37U78MS9Ll+qDz5LZkKQEw7/EJP4cXhZ+AvN/5UoRg+p/Hze+5owLlbAj4Xzg4HAZcQlU/j1kTYxBaWw7m/BcE1HDNGREaqtYB26zrEnGFxZhulmUli+6XasWeTlWwUI+cfarfz7Uit0zR5bIEL53VM9+ClkCTuAyyps37U78MS9Ll+qDz5LZkKQEw7/EJP4cXhZ+AvN/5UoRg+p/Hze+5owLlbAj4Xzg4HAZcQlRvweUp/3mQErAOxzU6f9vq58MRqft40xbnCepyNf7CjLhdGVmIp+KpHyJ3X3GcAGmE2Y/div1ZAPxCVT+PWRNjEFpbDub8FwTUcM0ZERqq1gHbrOsScYXFmG6WZSWL7pdqxZ5OVbBQj5x9qt/PtSK3TNHlsgQvndUz34KWQJO4DLKmzftTvwxL0uX6oPPktmQpATDv8Qk/hxeFn4C83/lShGD6n8fN77mjAuVsCPhfODgcBlxCVT+PWRNjEFpbDub8FwTUcM0ZERqq1gHbrOsScYXFmG6WZSWL7pdqxZ5OVbBQj5x9qt/PtSK3TNHlsgQvndUz34KWQJO4DLKmzftTvwxL0uX6oPPktmQpATDv8Qk/hxeFn4C83/lShGD6n8fN77mjAuVsCPhfODgcBlxCVG/B5Sn/eZASsA7HNTp/2+rnwxGp+3jTFucJ6nI1/sKMuF0ZWYin4qkfIndfcZwAaYTZj92K/VkA/EJVP49ZE2MQWlsO5vwXBNRwzRkRGqrWAdus6xJxhcWYbpZlJYvul2rFnk5VsFCPnH2q38+1IrdM0eWyBC+d1TPfgpZAk7gMsqbN+1O/DEvS5fqg8+S2ZCkBMO/xCT+HF4WfgLzf+VKEYPqfx83vuaMC5WwI+F84OBwGXEJVP49ZE2MQWlsO5vwXBNRwzRkRGqrWAdus6xJxhcWYbpZlJYvul2rFnk5VsFCPnH2q38+1IrdM0eWyBC+d1TPfgpZAk7gMsqbN+1O/DEvS5fqg8+S2ZCkBMO/xCT+HF4WfgLzf+VKEYPqfx83vuaMC5WwI+F84OBwGXEJUb8HlKAIZYABgDsKhJbSAAAAACBMweuD9VkeFR5xmbajfPt0PJfs/5kPherR5yyJJyPAVC5BNY537cdQJE5qWYIsW0YFkxEAtvdE4Hc5RKitt+gjp6vkAQOIOpb9FwQL2bdl7oEQ0RXZ9/pYyFENW4AAAAXBoUdAQliAAcLAQABIwMBAQVdABAAAAxuCgGDI6D5AAA="
	data, err := base64.StdEncoding.DecodeString(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := indexBooruSevenZipWithLimit(data, 1<<20); err == nil {
		t.Fatal("7z whose skipped entries expand past the cap was accepted")
	}
	// With a limit large enough for the padding the same archive still lists.
	listing, _, err := indexBooruSevenZipWithLimit(data, 4<<20)
	if err != nil || len(listing.Files) != 1 || listing.Skipped != 1 {
		t.Fatalf("archive under the cap was not listed: %+v %v", listing, err)
	}
}
