package ami_test

import (
	"context"
	"testing"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/linkup"
)

func TestAnswer(t *testing.T) {
	cases := []struct {
		call
		want ami.Answer
	}{
		{call{"exa", "POST", "/answer", `"query":"q"`,
			`{"answer":"A","citations":[{"url":"https://a.com","title":"T"}]}`},
			ami.Answer{Content: "A", Citations: []ami.Citation{{Title: "T", URL: "https://a.com"}}}},
		{call{"tavily", "POST", "/search", `"include_answer":"basic"`,
			`{"answer":"A","results":[{"title":"T","url":"https://a.com","content":"s"}]}`},
			ami.Answer{Content: "A", Citations: []ami.Citation{{Title: "T", URL: "https://a.com"}}}},
		{call{"olostep", "POST", "/v1/answers", `"task":"q"`,
			`{"id":"answer_1","result":{"json_content":"A","sources":["https://a.com"]}}`},
			ami.Answer{Content: "A", Citations: []ami.Citation{{URL: "https://a.com"}}}},
		{call{"linkup", "POST", "/v1/search", `"outputType":"sourcedAnswer","depth":"standard"`,
			`{"answer":"A","sources":[{"name":"T","url":"https://a.com","snippet":"s"}]}`},
			ami.Answer{Content: "A", Citations: []ami.Citation{{Title: "T", URL: "https://a.com"}}}},
		{call{"perplexity", "POST", "/v1/agent", `"input":"q","effort":"fast"`,
			`{"status":"completed","output":[{"type":"search_results","results":[{"title":"T","url":"https://a.com"}]},{"type":"message","content":[{"type":"output_text","text":"A"}]}]}`},
			ami.Answer{Content: "A", Citations: []ami.Citation{{Title: "T", URL: "https://a.com"}}}},
		{call{"youcom", "POST", "/v1/answer", `"query":"q"`,
			`{"answer":"A","citations":[{"source":"https://a.com","excerpts":["x"]}],"results":{"web":[{"url":"https://a.com","title":"T"}]}}`},
			ami.Answer{Content: "A", Citations: []ami.Citation{{Title: "T", URL: "https://a.com"}}}},
		{call{"parallel", "POST", "/v1/responses", `"model":"parallel"`,
			`{"status":"completed","output":[{"type":"web_search_call"},{"type":"message","content":[{"type":"output_text","text":"A","annotations":[{"type":"url_citation","url":"https://a.com","title":"T"}]}]}]}`},
			ami.Answer{Content: "A", Citations: []ami.Citation{{Title: "T", URL: "https://a.com"}}}},
		{call{"brave", "POST", "/res/v1/chat/completions", `"enable_citations":true`, sse(
			`{"choices":[{"delta":{"content":"A"}}]}`,
			`{"choices":[{"delta":{"content":"<citation>{\"url\":\"https://a.com\",\"number\":1}</citation>"}}]}`)},
			ami.Answer{Content: "A", Citations: []ami.Citation{{URL: "https://a.com"}}}},
		{call{"deepseek", "POST", "/chat/completions", `"stream":true`, sse(
			`{"choices":[{"delta":{"content":"A"}}]}`,
			`{"choices":[{"delta":{"content":"","annotations":[{"type":"url_citation","url_citation":{"url":"https://a.com","title":"T"}}]},"finish_reason":"stop"}]}`)},
			ami.Answer{Content: "A", Citations: []ami.Citation{{Title: "T", URL: "https://a.com"}}}},
	}
	if n := implementing[ami.Answerer](); len(cases) != n {
		t.Fatalf("%d answer cases for %d answerers", len(cases), n)
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			ans, err := serve[ami.Answerer](t, tc.call).Answer(context.Background(), ami.AnswerRequest{Query: "q"})
			if err != nil {
				t.Fatal(err)
			}

			if ans.Content != tc.want.Content || len(ans.Raw) == 0 {
				t.Errorf("Content=%q Raw=%d bytes, want %q and non-empty Raw",
					ans.Content, len(ans.Raw), tc.want.Content)
			}

			if len(ans.Citations) != len(tc.want.Citations) || ans.Citations[0] != tc.want.Citations[0] {
				t.Errorf("citations = %+v, want %+v", ans.Citations, tc.want.Citations)
			}
		})
	}
}

func TestAnswerStructuredLinkup(t *testing.T) {
	c := serve[ami.Answerer](t, call{"linkup", "POST", "/v1/search", `"outputType":"structured","includeSources":true`,
		`{"data":{"year":2026},"sources":[{"name":"T","url":"https://a.com"}]}`})

	ans, err := c.Answer(context.Background(), ami.AnswerRequest{Query: "q",
		Options: &linkup.AnswerOptions{StructuredOutputSchema: `{"type":"object"}`}})
	if err != nil {
		t.Fatal(err)
	}

	if ans.Content != `{"year":2026}` || len(ans.Citations) != 1 {
		t.Errorf("Content=%q citations=%+v, want the data object and one source", ans.Content, ans.Citations)
	}
}
