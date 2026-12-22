package booru

import (
	"strings"
	"unicode"
)

// MaxQueryRewrites caps the extra provider searches one empty search may
// trigger. Each provider host allows about one request a second, so every
// guess adds a second, and multi-source searches stack up.
const MaxQueryRewrites = 2

// SupportsQueryRewrite reports whether a source searches space-separated
// tags whose words are joined with underscores. Philomena separates tags
// with commas and keeps spaces inside them, and keyword sources (Pawchive,
// Kemono, Pixiv, X, Shimmie's keyword path) already match free text.
func (s Source) SupportsQueryRewrite() bool {
	switch s.Engine {
	case "gelbooru", "danbooru", "e621", "moebooru":
		return true
	}
	return false
}

// rewriteToken is one tag of the query: a fixed token passed through as
// typed, or a group of plain words that probably name one tag.
type rewriteToken struct {
	fixed string
	words []string
}

// QueryRewrites returns alternative queries to try when query found
// nothing, best guess first, at most MaxQueryRewrites. It returns nil when
// the query does not look like words typed with spaces or commas instead of
// a tag site's format.
//
// known, when not nil, reports whether a tag exists on the site (from a
// downloaded tag list). It picks the right name order and splits runs of
// three or more words; without it only two-word runs are joined.
//
// "kaguya shinomiya, black_shirt" gives "kaguya_shinomiya black_shirt" and
// then "shinomiya_kaguya black_shirt" (name order reversed).
func QueryRewrites(query string, known func(string) bool) []string {
	tokens, ok := parseRewriteTokens(query, known)
	if !ok {
		return nil
	}
	seen := map[string]bool{strings.Join(strings.Fields(query), " "): true}
	var out []string
	add := func(candidate string) {
		if candidate == "" || seen[candidate] || len(out) >= MaxQueryRewrites {
			return
		}
		seen[candidate] = true
		out = append(out, candidate)
	}
	if known != nil {
		// For each group, the order the tag list knows.
		add(renderRewrite(tokens, func(i int, joined, reversed string) string {
			if !known(joined) && reversed != "" && known(reversed) {
				return reversed
			}
			return joined
		}))
	}
	add(renderRewrite(tokens, func(int, string, string) string { return "" }))
	// Then the first two-word name in family-name-first order.
	first := -1
	for i, token := range tokens {
		if len(token.words) == 2 {
			first = i
			break
		}
	}
	if first >= 0 {
		add(renderRewrite(tokens, func(i int, joined, reversed string) string {
			if i == first {
				return reversed
			}
			return joined
		}))
	}
	return out
}

// renderRewrite joins each group with underscores. pick chooses between the
// group's typed order and its reversed order (only for two words); an empty
// pick means typed order.
func renderRewrite(tokens []rewriteToken, pick func(i int, joined, reversed string) string) string {
	parts := make([]string, 0, len(tokens))
	for i, token := range tokens {
		if token.words == nil {
			parts = append(parts, token.fixed)
			continue
		}
		// Tag sites store tags in lower case; some match case-sensitively.
		joined := strings.ToLower(strings.Join(token.words, "_"))
		reversed := ""
		if len(token.words) == 2 {
			reversed = strings.ToLower(token.words[1] + "_" + token.words[0])
		}
		if chosen := pick(i, joined, reversed); chosen != "" {
			joined = chosen
		}
		parts = append(parts, joined)
	}
	return strings.Join(parts, " ")
}

// orSyntax reports a token from Danbooru/Gelbooru OR-group syntax, which
// a rewrite would break. Parentheses inside a tag, as in saber_(fate), are
// ordinary characters.
func orSyntax(token string) bool {
	switch strings.ToLower(token) {
	case "(", ")", "{", "}", "~", "or", "and", "||":
		return true
	}
	return strings.HasPrefix(token, "(") || strings.HasPrefix(token, "{") || strings.HasPrefix(token, "~") ||
		strings.HasSuffix(token, "}")
}

// parseRewriteTokens splits query into tags. With commas, each
// comma-separated part is one tag. Without commas, two plain words in a row
// form one tag; longer runs are split with known when there is one and
// otherwise left alone. Words that already look like tags (underscores,
// metatags, negation, wildcards) stand alone and break up runs. ok is false
// when there is nothing to rewrite.
func parseRewriteTokens(query string, known func(string) bool) ([]rewriteToken, bool) {
	fields := strings.Fields(strings.ReplaceAll(query, ",", " , "))
	if len(fields) == 0 {
		return nil, false
	}
	for _, field := range fields {
		if orSyntax(field) {
			return nil, false
		}
	}
	var tokens []rewriteToken
	if strings.Contains(query, ",") {
		for _, part := range strings.Split(query, ",") {
			words := strings.Fields(part)
			switch {
			case len(words) == 0:
				continue
			case len(words) == 1:
				tokens = append(tokens, rewriteToken{fixed: words[0]})
			default:
				for _, word := range words {
					if !plainRewriteWord(word) {
						// "rating:safe black shirt" between commas is not one tag.
						return nil, false
					}
				}
				tokens = append(tokens, rewriteToken{words: words})
			}
		}
		// A lone tag between commas is still a change: "a, b" -> "a b".
		return tokens, len(tokens) > 0
	}
	grouped := false
	var run []string
	flush := func() {
		groups := splitRun(run, known)
		for _, group := range groups {
			if len(group) == 1 {
				tokens = append(tokens, rewriteToken{fixed: group[0]})
				continue
			}
			tokens = append(tokens, rewriteToken{words: group})
			grouped = true
		}
		run = nil
	}
	for _, word := range fields {
		if plainRewriteWord(word) && !strings.Contains(word, "_") {
			run = append(run, word)
			continue
		}
		flush()
		tokens = append(tokens, rewriteToken{fixed: word})
	}
	flush()
	return tokens, grouped
}

// splitRun groups a run of plain words typed without commas. Two words are
// one tag. Longer runs ("kaguya shinomiya black shirt") are ambiguous: with
// a tag list, take the longest known tag at each position; without one,
// keep the words as separate tags.
func splitRun(run []string, known func(string) bool) [][]string {
	switch {
	case len(run) == 0:
		return nil
	case len(run) == 2:
		return [][]string{run}
	case len(run) == 1 || known == nil:
		out := make([][]string, len(run))
		for i, word := range run {
			out[i] = []string{word}
		}
		return out
	}
	var out [][]string
	for at := 0; at < len(run); {
		size := 1
		for n := min(len(run)-at, 6); n >= 2; n-- {
			words := run[at : at+n]
			joined := strings.ToLower(strings.Join(words, "_"))
			if known(joined) || (n == 2 && known(strings.ToLower(words[1]+"_"+words[0]))) {
				size = n
				break
			}
		}
		out = append(out, run[at:at+size])
		at += size
	}
	return out
}

// plainRewriteWord reports whether word can be part of a multi-word tag:
// no metatag colon, negation or wildcard.
func plainRewriteWord(word string) bool {
	if word == "" || strings.ContainsAny(word, ":*?") || strings.HasPrefix(word, "-") {
		return false
	}
	for _, r := range word {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}
