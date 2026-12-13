package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

// These RAR5 fixtures were made with RAR 7.00 for this test. Each holds two
// copies of the same 1x1 PNG under chapter/, plus non-media members:
//
//	plain: notes.txt and a stored symlink link.png (both must be skipped)
//	solid: notes.txt, solid compression
//	encrypted: file data encrypted with a password (entries skipped)
//	headerEncrypted: file names encrypted too (archive refused)
//	splitPart1: first 1 KiB volume of a three-volume archive of big.png
//	bomb: 64 KiB of zeros compressed into about 100 bytes
const (
	booruRarPlainFixture           = "UmFyIRoHAQDz4YLrCwEFBwAGAQGAgIAArFDWai0CAwvFAATFAKSDAlEP2gKAAAEPY2hhcHRlci8wMDEucG5nCgMT6ssda9+okhKJUE5HDQoaCgAAAA1JSERSAAAAAQAAAAEIAgAAAJB3U94AAAAMSURBVHicY/jPwAAAAwEBAMn+ku8AAAAASUVORK5CYIKmjsmJLQIDC8UABMUApIMCUQ/aAoAAAQ9jaGFwdGVyLzAwMi5wbmcKAxPqyx1rhBaTEolQTkcNChoKAAAADUlIRFIAAAABAAAAAQgCAAAAkHdT3gAAAAxJREFUeJxj+M/AAAADAQEAyf6S7wAAAABJRU5ErkJggnllnXgnAgMLnAAEyAGkgwLqtLWagAUBCW5vdGVzLnR4dAoDE+rLHWsEVpQSxoUZJAJPsy3+FfNXBBwQQb/F2D9l1qRbn0XtyrgVudg4AgMfAAQP/8MCAAAAAIAAAQhsaW5rLnBuZwoDE+rLHWsEVpQSEwUBAA9jaGFwdGVyLzAwMS5wbmdlM9RwHwIDCwABAO2DAYAAAQdjaGFwdGVyCgMT6ssda9+okhIdd1ZRAwUEAA=="
	booruRarSolidFixture           = "UmFyIRoHAQAJ78hvCwEFBwQGAQGAgIAAbY2wvycCAwvHAATIAaSDAuq0tZqAHQEJbm90ZXMudHh0CgMT6ssdawRWlBLC3EQlZGMvkz/i0pBmAtTiqkRZTBFcAURBogISlbmtrRucGcGbWpwNwVtamhokcGaXCu77uODso9R7APex+upCLHU0JH/yIGQWRA0tAgMLrQAExQCkgwJRD9oCwB0BD2NoYXB0ZXIvMDAxLnBuZwoDE+rLHWvfqJISRTUqwjPCQbgwACGiLIsi9TTC3xtl4WGzFemuzp631VRkSt9u8uQ8mgOXR+e8BS6swS0CAwuFAATFAKSDAlEP2gLAHQEPY2hhcHRlci8wMDIucG5nCgMT6ssda4QWkxJGHgL4+qIQmrofAgMLAAEA7YMBwAABB2NoYXB0ZXIKAxPqyx1r36iSEh13VlEDBQQA"
	booruRarEncryptedFixture       = "UmFyIRoHAQDz4YLrCwEFBwAGAQGAgIAAOkJY2l4CAzzgAATFAKSDAk228NKABQEPY2hhcHRlci8wMDEucG5nMAEAAw9/hwFtixITxJ0rV4gMesZZIZIQsrCLUPNcN02qSuCC5jecuhTAwHsbP8S4uAoDE+rLHWvfqJISgAjlcUWn6twbXWJBjsktEUv7E0ekev5l90sDuFIRAXscIuKJ60TAMBfvcDM7011Vs0CoiuU21A2RVQuEhznBakb5dskBp/ntD0/ywSPJeea2xAI5dlXmh5icractsVrlvsrtyl4CAzzgAATFAKSDAk228NKABQEPY2hhcHRlci8wMDIucG5nMAEAAw9/hwFtixITxJ0rV4gMesZZPO/wUX2MjbsZV2fkBpi2PTecuhTAwHsbP8S4uAoDE+rLHWuEFpMSuYq4u5R1eqWAEFHk6fT1PzYBfXbg80PmqsfaCAkRe2Qf/F9ayjQmjQAhHQ6L5q6P/5XVGmkmF031ro+K3RwX+ntallJ6OfakbLSJJcOk5JHJKwWNb/FgVDrGEHwSm5JNqDxZ01gCAzygAATIAaSDAkpJpdWABQEJbm90ZXMudHh0MAEAAw9/hwFtixITxJ0rV4gMesZZ4ul9M2KwU+GSLa6SadgufDecuhTAwHsbP8S4uAoDE+rLHWsEVpQS+/2sfZQEK0Ty/0JpA7Ah3cFcXs4C1ACkX7FKcmaIIDJlM9RwHwIDCwABAO2DAYAAAQdjaGFwdGVyCgMT6ssda9+okhIdd1ZRAwUEAA=="
	booruRarHeaderEncryptedFixture = "UmFyIRoHAQB4ZGliIQQAAAEPx62cqZKuGUceUiMuIwScYi9FVhJ1544U3p7FLiGAMSR7JuPiTPb1IFFcwSWfUSxmgt0PHiWnsoigAF2QWnxJRvD3qv+XaB6D6HIHnjyzAyZ+PeMcKFaEUY5LITLBmsuQdSbUVMC6YmI9vjWBWa4xQCqarzcWPNKG9QSlDPzS1Uq8Xc6Xv3BzepDo44i1f7zVp7HlvhDdUdIQNz1RAUX2ABxhIIAvscnz19eDhHHgzZgDtjriQwyBcbrYghNPvF//6SZkaAsOcftRT2Y8D2L9QstQOc+nyTr9ruLAH/J//Mwr2PNq8aQIk2FyguxxdRYM4g1rQKqS9EXUD0n42iY6F6LeRtMjvEWEYlkNGu1lf2W0uw5OaSEoxnf8wfmOdPB1Znk6i9z+T7nkEMfcWVh17ubXFHqhFRZmJksZxm/mIscXu8DUAEAVEVhcfrNqFqmB09sDGwILKGHwMy2noWnAmJ+W3QMPqK7GX1exYtgGD2jBmRS8qGUw+zUL/0mcajmuZopQAJR4VUe+ZmaogLSr9vk1g5pH+obq0cIs9owVZfiJ0+qLM6pKj3d1kVl+AlCF0j95bBkiK+Oneo6DX31uJ1ocTVo9VG5tn6JUW2w21o0/CwBvgGOGHQVVZus2NX02Tx/m2UWYHGcb0/X+DVcwAQcY1VD/bRIGXNSm0cLocrngE53wqz+5/DlUbyebACg6HF4wnfoj52rWEex6/jFb/RrCwKlyrWNvvg/0KYoELfbUmeMh8XlbjOqro+9UFWlCFA0vcUdPVKy0/qE0VwaHx1Y88ZCGnWhJfGWjIA=="
	booruRarSplitPart1Fixture      = "UmFyIRoHAQBt4SgnCwEFBwEGAQGAgIAAbr/1RCUCEwvnBgTEE6SDAvdKZXGAAAEHYmlnLnBuZwoDE/nLHWtcasYyxqRaJly+rBpASsPe/znJtQgMOtYtxRiuM9jW3MPwakZC7/ScZgJi59WgocPNUMEB80e/kwaBY086M1bOpJeFcfDE8ZjBJ78OY1qMGQCfWiAXTEc/wf4fH7/Xq8SH5rw6TR4jUwnwXSlA4mGHmwyK9PAOtPSxPVhYxipDRKaNGAv4sfc9if87VQpQXaH3yp23IkUuSKCPzloL+Rh8vq/KFBTmF+iNUyAB0Udf9dW0E+A7OZiaAidYbZPlY57maZCmGaNq4aiL7ormphDm2NtXXbdvty0YHzKCF7333vzOXfaxC8xpYak2+7MjyFUhDn9rbkkepU6Us4oGCNTP81CTRxB10YlMzlNAyE63dc8bhkkFqKpxO9pMfwX3jql0Bh1d3SDYqaTHRq9A4f5TMjcdq2g9DVhd5wuKXhFMSVPZCT7ehhioUC97gnvsa2nXgOOirOVpjPDjpHqOLZL9NyegJJspJNhl8fTKcGg8Vhor4spDJlg4+10v94OhiCXEaeg/Y4RCti0ksfK4VqrHk31XUmTfrif6IW8AxzUy/Dvka1P+q02NXCJY2mwTEK0UUSY4rKx9XL3eY8fGmgX8HbFq5kcPWt06VoNfIVlU5DDa8nn1O/N8AEN9ZeUSQzqv37NVA0zzXEqxrksPxMtHwNh+y++487iJP5NFgK2EDEJ5dHfy10emhokQPMzhYntQWLaCfQA7Cw7TgX1RZWkhGl7RLta76Ccgk64hr2OVa78v/YPSWdkWteMvbgh32n0+oURMLFBctvv7GhtylLED8JOPqPr5r+q4aPrtXDCFl9+9pU0knGV1tSwIQu4Wizdmdzb3IamKiU7dXBJmqHiFFu7Kkyw0xEGDRqNzMHaJg/t+agGdWEQAw9i3m57zCvy5BXJ3KUwk4rcrT0+/lqIA5Pvvkx6qIgm2227G7qEq23r7vVm/sbiEIYxRjRkpcuuH59cD5rs32gkoHk7OJZW76U9wWxqjBPwXq9MyGxSikNMVYzASyygIQ8cVICJBDbG8nyB6Y1xdeQnfubdhKBuz5/fMIzVgKzeePn/BZjydxjJnLZF3vk4oTFk55hHFpyuINHKRZwrCOhTMBXW9f2PqIDtceeOt2xC6W8b4pk4UAp5sMUdHBcMJw2eaZVUMmqfcft5o9fnu5BtQXItHUSYDBQQBAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=="
	booruRarBombFixture            = "UmFyIRoHAQDKCwyNDAEFCAAHAQGAgICAAGoVvhApAgMLmIAABICABKSDAuuOl9eABQEJemVyb3MudHh0CgMT+csda/HagDPBjhUCM/0e/tdyPUhw/a/w/+3+C/wX+AAdd1ZRAwUEAA=="
	booruRarPNG                    = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"
)

func decodeBooruRarFixture(t *testing.T, fixture string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(fixture)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestBooruRarListsAndServesOnlySafeMedia(t *testing.T) {
	want := decodeBooruRarFixture(t, booruRarPNG)
	for _, tc := range []struct {
		name, fixture, format string
		skipped               int
	}{
		{"plain", booruRarPlainFixture, "rar", 2},
		{"solid", booruRarSolidFixture, "cbr", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := decodeBooruRarFixture(t, tc.fixture)
			listing, open, err := openBooruArchiveEntriesWithLimit(data, tc.format, 256<<20)
			if err != nil {
				t.Fatal(err)
			}
			if len(listing.Files) != 2 || listing.Skipped < tc.skipped ||
				listing.Files[0].Name != "chapter/001.png" || listing.Files[1].Name != "chapter/002.png" {
				t.Fatalf("unexpected RAR listing: %+v", listing)
			}
			// The second member needs the first decoded in a solid archive.
			for _, selected := range listing.Files {
				got, mime, err := readBooruArchiveStreamWithLimit(context.Background(), func() (io.ReadCloser, error) {
					return open(selected.Index)
				}, selected, 256<<20)
				if err != nil || mime != "image/png" || !bytes.Equal(got, want) {
					t.Fatalf("RAR member %s not served intact: %q %v", selected.Name, mime, err)
				}
			}
			if _, err := open(listing.Files[1].Index + 100); err == nil {
				t.Fatal("unlisted RAR index opened")
			}
		})
	}
}

func TestBooruRarSkipsEncryptedEntriesAndRefusesEncryptedHeaders(t *testing.T) {
	listing, _, err := openBooruArchiveEntriesWithLimit(decodeBooruRarFixture(t, booruRarEncryptedFixture), "rar", 256<<20)
	if err == nil || len(listing.Files) != 0 || !strings.Contains(err.Error(), "password-protected") {
		t.Fatalf("encrypted RAR members offered or not explained: %+v %v", listing, err)
	}
	if _, _, err := openBooruArchiveEntriesWithLimit(decodeBooruRarFixture(t, booruRarHeaderEncryptedFixture), "rar", 256<<20); err == nil {
		t.Fatal("header-encrypted RAR accepted")
	}
}

func TestBooruRarSplitVolumeNeverServes(t *testing.T) {
	listing, open, err := openBooruArchiveEntriesWithLimit(decodeBooruRarFixture(t, booruRarSplitPart1Fixture), "rar", 256<<20)
	if err != nil {
		return // Refusing the volume outright is fine.
	}
	for _, selected := range listing.Files {
		if _, _, err := readBooruArchiveStreamWithLimit(context.Background(), func() (io.ReadCloser, error) {
			return open(selected.Index)
		}, selected, 256<<20); err == nil {
			t.Fatalf("partial RAR volume member served: %+v", selected)
		}
	}
}

func TestBooruRarRejectsExpansionBombsAndWrongMagic(t *testing.T) {
	bomb := decodeBooruRarFixture(t, booruRarBombFixture)
	if _, _, err := openBooruArchiveEntriesWithLimit(bomb, "rar", 8<<10); err == nil ||
		!strings.Contains(err.Error(), "expands") {
		t.Fatalf("RAR expansion bomb accepted: %v", err)
	}
	for _, data := range [][]byte{nil, []byte("<html>"), []byte("Rar!\x1a\x07\x02\x00garbage"), bytes.Repeat([]byte{0}, 64)} {
		if _, _, err := openBooruArchiveEntriesWithLimit(data, "rar", 256<<20); err == nil {
			t.Fatalf("invalid input accepted as RAR: %q", data)
		}
	}
	plain := decodeBooruRarFixture(t, booruRarPlainFixture)
	if _, _, err := openBooruArchiveEntriesWithLimit(plain, "rar", int64(len(plain)-1)); err == nil {
		t.Fatal("RAR larger than the size limit accepted")
	}
}

// A listing with no media must stay an empty JSON list after the cache hit.
// A cached null made the inspector crash on files.length.
func TestBooruRarEmptyListingStaysAListWhenCached(t *testing.T) {
	data := decodeBooruRarFixture(t, booruRarBombFixture) // Only zeros.txt.
	for i := 0; i < 2; i++ {
		listing, _, err := openBooruArchiveEntriesWithLimit(data, "rar", 256<<20)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(listing)
		if err != nil || listing.Files == nil || !strings.Contains(string(encoded), `"files":[]`) {
			t.Fatalf("listing %d encodes without a file list: %s %v", i, encoded, err)
		}
	}
}

// A real 1-frame H.264 QuickTime clip.mov (ffmpeg) and an extensionless file
// "QO", like the owner's Pawchive RAR. The MOV must be offered as video.
const booruRarMovFixture = "UmFyIRoHAQDz4YLrCwEFBwAGAQGAgIAAxs6/JCYCAwuOBwTaC6SDAj347WqABQEIY2xpcC5tb3YKAxOx5B1rF7mECs0eigM3dVQzMvRQRnKeCEeKugEAkaGeGipFrrckIW1ESBWgTQCRpPDQIayN442o3G425LJdIaDQbxKiR8DKhG26qldBoEGgSNVojSISCiBBoNN0hFXJedbtK7SoSPh8seZ3w53nO9zHL8g758zvln/93vdGZ8XQQQ4TENt6vCiiGr5DW3Q3mS0ucn/a4uaG68+73Vy5me/pfTO+WjSzcvB0EdHlff8WptCejhIrOvnRUvH5yieIiNDqYrGKUikkQLD63X6XUwhM6PZxyEg3WKRjuvW2zhQjNTTnYQ0mziiMwwvY2Hh5I+JWSXXWzVkgc1MONHSExxsgooQtO1oMYFJqZlqKgVAT0RWAbTbdWqh/GTH8iKBm7cB6KdqderSignuBxk9pGCxTJnnIvQWwKj1VfXDCQsUCC0Adq0ddWMzEwABgEKh71QCWy+64ZUQijwic221ATOJaxF1odUtXcCUViGXyhbQCzVMEKiLBoIVQh1WnowesRV3lXWGBb4UwzQF4Qyo72C+XapmScVlQ4AirHlQAfVn72rNAhDHYGqw2fbMQYo4zywLsGGLBGeE0nwxWC6IICkSDQmdXGBsMDBVODItFsm2hUzboHxno8HDNNoXrGjNBVkxGSdqozDTJl149ZWoNSm60TVhVVT2yOwxzU9dpUGlYnhfYtYL5awJU8SZF0uVB9gZKufWV2Mujnh+is+wi5THKI8YJwEk5ISK8eGCiSoE09GfpNzWqNDFJgY6cTJ4PXh1MPRK7JEVmrjv+XZqHfL3XP4fAhzLn70Pn+cHxePKzdKf7sjOHuT9nAv7JT23LLK6Gz+bjSLTAQmRUyVE2rm2P9BD/fy+L72hwNV1XchqyKu420twJNf/lF/r+XblnXhgicc7cEMujwJVXM9ji7RoiI3/rO5sl1d65I5hCa2/FjjI3L9F7ITv+yX6cpGrAKcg0zKHTrBc5WXBUbW6MH+F5eJYfbRi+32QaE2wQGBL3e4649Lr3u/16BdMcEY1TbiZg3gXlhfIayspL4o6fT63XjxKTy/vKQ2vbID4fVIfoJpTlElE5qLbVMv8yy7a4twuD08g+PMCDe3PghxKhb+bR7ufkF19uY9PTz6WX27tu2fr8fXyc/9aenFl+8aB6NF1/OKLpj6YQlQytMsnLA1tpH2POEUvKi6+9UqGs7LH+XE5FheEuzuN5YMl9Dgdj0FjDGopQ1EwT3HCpIAIDC4cABIcApIMCv4a2q4AAAQJRTwoDE7HkHWsY1DsLUU8gZGF0YR13VlEDBQQA"

func TestBooruRarServesQuickTimeMovAsVideo(t *testing.T) {
	listing, open, err := openBooruArchiveEntriesWithLimit(decodeBooruRarFixture(t, booruRarMovFixture), "rar", 256<<20)
	if err != nil || len(listing.Files) != 1 || listing.Files[0].Name != "clip.mov" ||
		listing.Files[0].Format != "mov" || listing.Skipped != 1 {
		t.Fatalf("MOV not listed or QO not skipped: %+v %v", listing, err)
	}
	selected := listing.Files[0]
	got, mime, err := readBooruArchiveStreamWithLimit(context.Background(), func() (io.ReadCloser, error) {
		return open(selected.Index)
	}, selected, 256<<20)
	if err != nil || mime != "video/mp4" || uint64(len(got)) != selected.Bytes || 1498 != len(got) {
		t.Fatalf("MOV not served as playable video: %q %d %v", mime, len(got), err)
	}
}

func TestBooruArchiveMovSignature(t *testing.T) {
	for _, data := range []string{"\x00\x00\x00\x14ftypqt  \x00\x00", "\x00\x00\x00\x08wide\x00\x00\x00\x00", "\x00\x00\x01\x00moov\x00\x00\x00\x00"} {
		if booruArchiveContentType("mov", []byte(data)) != "video/mp4" {
			t.Fatalf("QuickTime header rejected: %q", data)
		}
	}
	for _, data := range []string{"<html>malware", "\x00\x00\x00\x14ftypavif\x00\x00", "\x00\x00\x00\x08junk\x00\x00\x00\x00"} {
		if booruArchiveContentType("mov", []byte(data)) != "" {
			t.Fatalf("non-QuickTime bytes accepted as MOV: %q", data)
		}
	}
}
