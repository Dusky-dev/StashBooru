package sqlite

/*
#include <stdlib.h>
int stash_register_natural_ci(void);
int stash_natural_ci_compare(void *unused, int n1, const void *a, int n2, const void *b);
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/WithoutPants/sortorder/casefolded"
)

// The NATURAL_CI collation (case-insensitive natural sort) is registered on
// every connection through SQLite's auto-extension mechanism, like sqlite-vec.
func init() {
	if rc := C.stash_register_natural_ci(); rc != 0 {
		panic(fmt.Sprintf("registering NATURAL_CI collation: sqlite error %d", int(rc)))
	}
}

//export stashNaturalLessTail
func stashNaturalLessTail(a *C.char, alen C.int, b *C.char, blen C.int) C.int {
	s1 := unsafe.String((*byte)(unsafe.Pointer(a)), int(alen))
	s2 := unsafe.String((*byte)(unsafe.Pointer(b)), int(blen))
	if casefolded.NaturalLess(s1, s2) {
		return 1
	}
	return 0
}

// naturalCompare runs the collation outside SQLite, for tests.
func naturalCompare(a, b string) int {
	pa := C.CBytes([]byte(a))
	pb := C.CBytes([]byte(b))
	defer C.free(pa)
	defer C.free(pb)
	return int(C.stash_natural_ci_compare(nil, C.int(len(a)), pa, C.int(len(b)), pb))
}
