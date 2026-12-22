package crayon

import "testing"

func TestFastPathParityMixedIndentation(t *testing.T) {
	tests := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{"c include", cLang, []string{"  \t    #include <stdio.h>"}},
		{"c define continuation", cLang, []string{
			"  \t    #define M(x) \\",
			"  \t    #x \\",
			"  2 \\",
			"  3",
		}},
		{"yaml explicit indent block scalar", yamlLang, []string{
			"a: |6",
			"     \t  key: val",
			"      next: val",
		}},
		{"c pure space control", cLang, []string{"        #include <stdio.h>"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			checkFastPathParity(t, tc.lang, tc.name, tc.lines)
		})
	}
}
