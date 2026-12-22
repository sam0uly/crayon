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
