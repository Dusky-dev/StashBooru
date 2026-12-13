package sqlite

import (
	"database/sql"
	"math/rand"
	"strings"
	"testing"

	"github.com/WithoutPants/sortorder/casefolded"
)

func goNaturalCompare(a, b string) int {
	switch {
	case casefolded.NaturalLess(a, b):
		return -1
	case casefolded.NaturalLess(b, a):
		return 1
	}
	return 0
}

func TestNaturalCICollationMatchesGo(t *testing.T) {
	fixed := []string{
		"", "a", "A", "b", "abc2", "ABC12", "abc100", "abc02", "abc2x", "x/y/z.jpg",
		"x/y/z10.jpg", "x/y/z9.jpg", "007", "7", "0", "00", "Ärger", "ärger", "zebra",
		"K", "k", "K", "日本2", "日本10", "a日本", "a\xff", "a\xffb", "ß", "SS",
	}
	for _, a := range fixed {
		for _, b := range fixed {
			if got, want := naturalCompare(a, b), goNaturalCompare(a, b); got != want {
				t.Errorf("compare(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}

	alphabet := []rune("aAbBzZ0123456789 /._-äÄéÉ日KKk")
	r := rand.New(rand.NewSource(1))
	random := func() string {
		n := r.Intn(12)
		out := make([]rune, n)
		for i := range out {
			out[i] = alphabet[r.Intn(len(alphabet))]
		}
		return string(out)
	}
	for range 200000 {
		a, b := random(), random()
		if r.Intn(4) == 0 {
			b = a + random()
		}
		if got, want := naturalCompare(a, b), goNaturalCompare(a, b); got != want {
			t.Fatalf("compare(%q, %q) = %d, want %d", a, b, got, want)
		}
	}
}

func TestNaturalCICollationInSQL(t *testing.T) {
	db, err := sql.Open(sqlite3Driver, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT column1 FROM (VALUES ('img10'),('IMG9'),('img010'),('img2'),('Img2')) ORDER BY column1 COLLATE NATURAL_CI, column1 DESC`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		got = append(got, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	// equal names (img2/Img2) fall through to the next ORDER BY term
	want := []string{"img2", "Img2", "IMG9", "img10", "img010"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}
