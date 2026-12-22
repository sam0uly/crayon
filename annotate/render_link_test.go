package annotate_test

import (
	"testing"

	"samouly.fun/crayon/annotate"
)

func TestRenderHTMLLinkTitleAttribute(t *testing.T) {
	tests := []struct {
		name, url, message, want string
	}{
		{
			name:    "quoted URL and title",
			url:     `https://example.com/search?q="crayon"&lang='go'`,
			message: `Say "hello" & 'goodbye'`,
			want:    `<a class="crayon-link" href="https://example.com/search?q=&quot;crayon&quot;&amp;lang=&#39;go&#39;" title="Say &quot;hello&quot; &amp; &#39;goodbye&#39;"><span style="text-decoration:underline;">link</span></a>`,
		},
		{
			name:    "event handler stays in title",
			url:     "https://example.com",
			message: "x onclick=alert(1) y",
			want:    `<a class="crayon-link" href="https://example.com" title="x onclick=alert(1) y"><span style="text-decoration:underline;">link</span></a>`,
		},
		{
			name: "empty message",
			url:  "https://example.com",
			want: `<a class="crayon-link" href="https://example.com"><span style="text-decoration:underline;">link</span></a>`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			const source = "link"
			got := annotate.RenderHTML(nil, source, nil, []annotate.Overlay{{
				Start: 0, End: len(source), Kind: annotate.Link, URL: test.url, Message: test.message,
			}})
			if got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestRenderANSILinkURLSanitization(t *testing.T) {
	tests := []struct {
		name, src, url, want string
	}{
		{
			name: "C1 escape sequences",
			src:  "link",
			url:  "https://x\u009c\u009b31m\u009d0;owned\u009c",
			want: "\x1b]8;;https://x31m0;owned\x1b\\\x1b[4mlink\x1b[0m\x1b]8;;\x1b\\",
		},
		{
			name: "C0 DEL and C1 bounds",
			src:  "link",
			url:  "https://a\x00\x1fb\x7f\u0080\u009fc",
			want: "\x1b]8;;https://abc\x1b\\\x1b[4mlink\x1b[0m\x1b]8;;\x1b\\",
		},
		{
			name: "C1 only URL",
			src:  "link",
			url:  "\u0080\u009c\u009f",
			want: "\x1b[4mlink\x1b[0m",
		},
		{
			name: "source and Unicode control",
			src:  "a\u009cb\x9cÜ€",
			url:  "https://example.com/Ü/€/🚀/a\u00a0b",
			want: "\x1b]8;;https://example.com/Ü/€/🚀/a\u00a0b\x1b\\\x1b[4ma\u009cb\x9cÜ€\x1b[0m\x1b]8;;\x1b\\",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := annotate.RenderANSI(nil, test.src, nil, []annotate.Overlay{{
				Start: 0, End: len(test.src), Kind: annotate.Link, URL: test.url,
			}})
			if got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}
