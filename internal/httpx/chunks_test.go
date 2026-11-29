package httpx

import "testing"

func TestTagFilterEverySplit(t *testing.T) {
	const in = `a<think>x</think>b<citation>{"url":"u"}</citation>c<answer>d</answer> 1<2 <br>`
	const want = "abcd 1<2 <br>"

	for i := 0; i <= len(in); i++ {
		for j := i; j <= len(in); j++ {
			var hidden []string
			f := &TagFilter{Hide: []string{"think", "citation"}, Unwrap: []string{"answer"},
				OnHidden: func(tag, content string) { hidden = append(hidden, tag+"="+content) }}

			got := f.Feed(in[:i]) + f.Feed(in[i:j]) + f.Feed(in[j:]) + f.Flush()
			if got != want {
				t.Fatalf("split at %d,%d: got %q, want %q", i, j, got, want)
			}

			if len(hidden) != 2 || hidden[0] != "think=x" || hidden[1] != `citation={"url":"u"}` {
				t.Fatalf("split at %d,%d: hidden = %q", i, j, hidden)
			}
		}
	}
}

func TestTagFilterTrailingPartialFlushes(t *testing.T) {
	f := &TagFilter{Hide: []string{"think"}}
	if got := f.Feed("x <th") + f.Flush(); got != "x <th" {
		t.Fatalf("got %q, want the held-back partial tag returned by Flush", got)
	}
}
