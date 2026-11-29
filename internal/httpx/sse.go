package httpx

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
)

// Event is one server-sent event.
type Event struct {
	Name string // the event: field, "" when the provider only sends data: lines
	ID   string
	Data []byte // data: lines joined with "\n"
}

// Stream sends in as JSON and yields the server-sent events of the response
// until it ends, "data: [DONE]" arrives, ctx ends, or the consumer stops.
// Stopping early closes the connection. A bare JSON line (NDJSON) is treated
// as one data event, since some providers stream that way.
func (c *Client) Stream(ctx context.Context, method, url string, extra http.Header, in any) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		resp, err := c.send(ctx, method, url, "text/event-stream", extra, in)
		if err != nil {
			yield(Event{}, err)
			return
		}

		defer resp.Body.Close()

		for ev, err := range readEvents(resp.Body) {
			if err != nil {
				yield(Event{}, fmt.Errorf("%s: read stream: %w", c.Provider, err))
				return
			}

			if string(ev.Data) == "[DONE]" || !yield(ev, nil) {
				return
			}
		}
	}
}

// readEvents parses a text/event-stream body.
func readEvents(r io.Reader) iter.Seq2[Event, error] {
	return func(yield func(Event, error) bool) {
		er := eventReader{br: bufio.NewReaderSize(r, 64<<10)}
		er.run(yield)
	}
}

// eventReader assembles server-sent events from lines.
type eventReader struct {
	br   *bufio.Reader
	size int
	ev   Event
	data [][]byte
}

// run reads lines until the stream ends, yielding each completed event.
func (er *eventReader) run(yield func(Event, error) bool) {
	for {
		line, err := er.br.ReadString('\n')
		if er.size += len(line); er.size > maxBody {
			yield(Event{}, errors.New("stream larger than 64 MiB"))
			return
		}

		if err != nil && err != io.EOF {
			yield(Event{}, err)
			return
		}

		done := er.add(strings.TrimRight(line, "\r\n"))
		if err == io.EOF {
			done = append(done, er.flush()...)
		}

		for _, ev := range done {
			if !yield(ev, nil) {
				return
			}
		}

		if err == io.EOF {
			return
		}
	}
}

// add takes one line and returns any events it completes.
func (er *eventReader) add(line string) []Event {
	switch {
	case line == "":
		return er.flush()
	case strings.HasPrefix(line, ":"): // comment or keep-alive
		return nil
	case line[0] == '{' || line[0] == '[': // a bare JSON line (NDJSON) is its own event
		return append(er.flush(), Event{Data: []byte(line)})
	}

	field, value, _ := strings.Cut(line, ":")
	value = strings.TrimPrefix(value, " ")
	switch field {
	case "data":
		er.data = append(er.data, []byte(value))
	case "event":
		er.ev.Name = value
	case "id":
		er.ev.ID = value
	}

	return nil
}

// flush returns the event built so far, if there is one, and starts a new one.
func (er *eventReader) flush() []Event {
	if len(er.data) == 0 && er.ev.Name == "" {
		return nil
	}

	ev := er.ev
	ev.Data = bytes.Join(er.data, []byte("\n"))
	er.ev, er.data = Event{}, nil
	return []Event{ev}
}

// Collect drains a chunk stream into the full text and deduplicated citations.
// On error it returns what arrived so far along with the error.
func Collect(chunks iter.Seq2[ami.Chunk, error]) (string, []ami.Citation, json.RawMessage, error) {
	var text strings.Builder
	var citations []ami.Citation
	var last json.RawMessage
	for ch, err := range chunks {
		if err != nil {
			return text.String(), Dedupe(citations), last, err
		}

		text.WriteString(ch.Text)
		citations = append(citations, ch.Citations...)
		last = ch.Raw
	}

	return text.String(), Dedupe(citations), last, nil
}
