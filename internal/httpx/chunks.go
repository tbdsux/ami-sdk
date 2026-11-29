package httpx

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
)

// Chunks streams in and maps each event through parse; ok=false skips the
// event. Events without data (such as a bare "event: done") are skipped.
// A chunk's Raw defaults to the event's data.
func (c *Client) Chunks(ctx context.Context, method, url string, extra http.Header, in any,
	parse func(Event) (ch ami.Chunk, ok bool, err error)) iter.Seq2[ami.Chunk, error] {
	return func(yield func(ami.Chunk, error) bool) {
		for ev, err := range c.Stream(ctx, method, url, extra, in) {
			if err == nil && len(ev.Data) == 0 {
				continue
			}

			var ch ami.Chunk
			ok := true
			if err == nil {
				ch, ok, err = parse(ev)
			}

			if err != nil {
				yield(ami.Chunk{}, err)
				return
			}

			if !ok {
				continue
			}

			if ch.Raw == nil {
				ch.Raw = json.RawMessage(ev.Data)
			}

			if !yield(ch, nil) {
				return
			}
		}
	}
}

// Lazy calls build each time the stream is ranged over, so state a parser
// keeps (a run ID, a tag filter) belongs to one pass over one stream.
func Lazy(build func() iter.Seq2[ami.Chunk, error]) iter.Seq2[ami.Chunk, error] {
	return func(yield func(ami.Chunk, error) bool) {
		for ch, err := range build() {
			if !yield(ch, err) {
				return
			}
		}
	}
}

// Fail is a stream that yields only err.
func Fail(err error) iter.Seq2[ami.Chunk, error] {
	return func(yield func(ami.Chunk, error) bool) { yield(ami.Chunk{}, err) }
}

// Then yields seq, then one more text chunk from tail() if seq ended without error.
func Then(seq iter.Seq2[ami.Chunk, error], tail func() string) iter.Seq2[ami.Chunk, error] {
	return func(yield func(ami.Chunk, error) bool) {
		for ch, err := range seq {
			if !yield(ch, err) || err != nil {
				return
			}
		}

		if t := tail(); t != "" {
			yield(ami.Chunk{Text: t}, nil)
		}
	}
}

// TagFilter removes the XML-style tags some providers mix into streamed text,
// such as <think>…</think> or <citation>{…}</citation>, even when a tag is
// split across deltas. Any other "<" passes through untouched.
type TagFilter struct {
	Hide     []string                  // tags removed along with their content
	Unwrap   []string                  // tags whose markers are removed but content kept
	OnHidden func(tag, content string) // receives each hidden tag's full content
	pending  string                    // a tail that may be the start of a tag
	inside   string                    // the hidden tag we're inside, "" if none
	hidden   strings.Builder
}

// Feed takes the next delta and returns the text that's safe to show.
func (f *TagFilter) Feed(s string) string {
	s = f.pending + s
	f.pending = ""
	var out strings.Builder
	for s != "" {
		if f.inside != "" {
			end := "</" + f.inside + ">"
			i := strings.Index(s, end)
			if i < 0 {
				k := partialSuffix(s, end)
				f.hidden.WriteString(s[:len(s)-k])
				f.pending = s[len(s)-k:]
				break
			}

			f.hidden.WriteString(s[:i])

			if f.OnHidden != nil {
				f.OnHidden(f.inside, f.hidden.String())
			}

			f.hidden.Reset()
			f.inside = ""
			s = s[i+len(end):]
			continue
		}

		i := strings.IndexByte(s, '<')
		if i < 0 {
			out.WriteString(s)
			break
		}

		out.WriteString(s[:i])
		s = s[i:]
		hide, n, partial := f.match(s)
		switch {
		case partial:
			f.pending = s
			return out.String()
		case n == 0: // an ordinary "<"
			out.WriteByte('<')
			s = s[1:]
		default:
			f.inside = hide
			s = s[n:]
		}
	}

	return out.String()
}

// match reports whether s starts with a known tag marker: the hidden tag it
// opens ("" for an unwrap marker), the marker length, or that s is a partial marker.
func (f *TagFilter) match(s string) (hide string, n int, partial bool) {
	try := func(marker string) bool {
		if strings.HasPrefix(s, marker) {
			n = len(marker)
			return true
		}

		partial = partial || (len(s) < len(marker) && strings.HasPrefix(marker, s))
		return false
	}

	for _, t := range f.Hide {
		if try("<" + t + ">") {
			return t, n, false
		}
	}

	for _, t := range f.Unwrap {
		if try("<"+t+">") || try("</"+t+">") {
			return "", n, false
		}
	}

	return "", 0, partial
}

// Flush returns text held back at the end of the stream. An unclosed hidden tag is dropped.
func (f *TagFilter) Flush() string {
	p := f.pending
	f.pending = ""
	if f.inside != "" {
		return ""
	}

	return p
}

// partialSuffix is the length of the longest proper prefix of tag that s ends with.
func partialSuffix(s, tag string) int {
	for k := min(len(s), len(tag)-1); k > 0; k-- {
		if strings.HasSuffix(s, tag[:k]) {
			return k
		}
	}

	return 0
}
