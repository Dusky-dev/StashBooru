// NATURAL_CI collation in C. The Go version ran through a cgo callback for
// every comparison, which made sorting by path or name several times slower
// than a built-in collation. This mirrors casefolded.NaturalLess: ASCII is
// compared here, and once a non-ASCII byte is reached the rest of both strings
// goes to the Go implementation, which continues from the same position.

#include <string.h>
#include "_cgo_export.h"

typedef struct sqlite3 sqlite3;
typedef struct sqlite3_api_routines sqlite3_api_routines;
extern int sqlite3_create_collation_v2(sqlite3 *, const char *, int, void *,
                                       int (*)(void *, int, const void *, int, const void *),
                                       void (*)(void *));
extern int sqlite3_auto_extension(void (*)(void));

#define STASH_SQLITE_UTF8 1

static int is_digit(unsigned char c) { return c >= '0' && c <= '9'; }
static unsigned char ascii_upper(unsigned char c) { return (c >= 'a' && c <= 'z') ? c - 32 : c; }

static int natural_less(const unsigned char *s1, int n1, const unsigned char *s2, int n2) {
	int i = 0, j = 0;
	while (i < n1 && j < n2) {
		unsigned char c1 = s1[i], c2 = s2[j];
		if ((c1 | c2) >= 0x80) {
			return stashNaturalLessTail((char *)(s1 + i), n1 - i, (char *)(s2 + j), n2 - j);
		}
		if (!is_digit(c1) || !is_digit(c2)) {
			c1 = ascii_upper(c1);
			c2 = ascii_upper(c2);
			if (c1 == c2) {
				i++;
				j++;
				continue;
			}
			return c1 < c2;
		}
		// numbers compare by value; fewer leading zeros first on a tie
		while (i < n1 && s1[i] == '0') i++;
		while (j < n2 && s2[j] == '0') j++;
		int z1 = i, z2 = j;
		while (i < n1 && is_digit(s1[i])) i++;
		while (j < n2 && is_digit(s2[j])) j++;
		int l1 = i - z1, l2 = j - z2;
		if (l1 != l2) return l1 < l2;
		int c = memcmp(s1 + z1, s2 + z2, l1);
		if (c != 0) return c < 0;
		if (z1 != z2) return z1 < z2;
	}
	return n1 < n2;
}

int stash_natural_ci_compare(void *unused, int n1, const void *a, int n2, const void *b) {
	(void)unused;
	if (natural_less(a, n1, b, n2)) return -1;
	if (natural_less(b, n2, a, n1)) return 1;
	return 0;
}

static int stash_natural_ci_init(sqlite3 *db, char **err, const sqlite3_api_routines *api) {
	(void)err;
	(void)api;
	return sqlite3_create_collation_v2(db, "NATURAL_CI", STASH_SQLITE_UTF8, 0, stash_natural_ci_compare, 0);
}

int stash_register_natural_ci(void) {
	return sqlite3_auto_extension((void (*)(void))stash_natural_ci_init);
}
