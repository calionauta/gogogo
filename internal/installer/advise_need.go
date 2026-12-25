// Installer engine: dependency-constrained need checks.
package installer

import "strings"

// wantsStdlibOnly reports whether need constrains itself to the standard
// library (so nothing in the capability table can be used).
//
// Multi-word signals are matched as substrings of the normalized need, not as
// tokens: "no dependencies" tokenizes to [no dependencies] and would never
// match either word alone, while "dependency-free" splits on the hyphen.
func wantsStdlibOnly(need string) bool {
	words := needWords(need)
	for _, s := range stdlibSignals {
		if strings.Contains(s, " ") || strings.Contains(s, "-") {
			if strings.Contains(needWordsJoined(need), s) {
				return true
			}
			continue
		}
		if wordHit(words, s) {
			return true
		}
	}
	return false
}

// needWordsJoined is need lowercased and whitespace-normalized, so a
// multi-word signal can be found as a substring without a tokenizer that
// would split it apart (needWords drops separators entirely).
func needWordsJoined(need string) string {
	return strings.Join(needWords(need), " ")
}
