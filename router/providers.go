package main

import (
	"net/http"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/brave"
	"github.com/tbdsux/ami-sdk/brightdata"
	"github.com/tbdsux/ami-sdk/browserbase"
	"github.com/tbdsux/ami-sdk/cloudflare"
	"github.com/tbdsux/ami-sdk/deepseek"
	"github.com/tbdsux/ami-sdk/exa"
	"github.com/tbdsux/ami-sdk/firecrawl"
	"github.com/tbdsux/ami-sdk/jina"
	"github.com/tbdsux/ami-sdk/linkup"
	"github.com/tbdsux/ami-sdk/olostep"
	"github.com/tbdsux/ami-sdk/parallel"
	"github.com/tbdsux/ami-sdk/perplexity"
	"github.com/tbdsux/ami-sdk/searxng"
	"github.com/tbdsux/ami-sdk/serpapi"
	"github.com/tbdsux/ami-sdk/serper"
	"github.com/tbdsux/ami-sdk/spider"
	"github.com/tbdsux/ami-sdk/tavily"
	"github.com/tbdsux/ami-sdk/tinyfish"
	"github.com/tbdsux/ami-sdk/valyu"
	"github.com/tbdsux/ami-sdk/youcom"
)

// capabilities are the router's endpoints, in display order.
var capabilities = []string{"search", "scrape", "crawl", "answer", "research"}

// field is one value a provider needs, saved in its record's config.
type field struct {
	Key      string
	Label    string
	Secret   bool
	Optional bool
	// Placeholder shows an example value; the label still says what the field is.
	Placeholder string
}

// conf holds a provider's saved field values by key.
type conf map[string]string

// sdk returns the ami.Config most providers take.
func (c conf) sdk() ami.Config {
	return ami.Config{APIKey: c["api_key"], BaseURL: c["base_url"], HTTPClient: upstream}
}

// upstream is the HTTP client every provider shares. http.DefaultClient keeps
// only 2 idle connections per host, so concurrent calls to one provider would
// keep paying for new TLS handshakes.
var upstream = func() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 64

	return &http.Client{Transport: t}
}()

// providerDef is one SDK provider the router can send requests to.
type providerDef struct {
	Name   string
	Label  string
	KeyURL string
	Fields []field
	New    func(conf) any
	// Caps lists the capabilities the client implements, filled in by init.
	Caps []string
	// Needs maps a capability to the optional field it can't run without.
	Needs map[string]string
}

// missing returns the label of the field that c lacks for capability, or ""
// when nothing is missing.
func (d *providerDef) missing(c conf, capability string) string {
	key := d.Needs[capability]
	if key == "" || c[key] != "" {
		return ""
	}

	for _, f := range d.Fields {
		if f.Key == key {
			label, _, _ := strings.Cut(f.Label, " (") // "SERP zone (for search)" reads as "SERP zone"
			return label
		}
	}

	return key
}

var (
	apiKey  = field{Key: "api_key", Label: "API key", Secret: true}
	baseURL = field{
		Key:         "base_url",
		Label:       "Base URL (optional, for proxies)",
		Optional:    true,
		Placeholder: "Leave blank to use the default",
	}
	keyed = []field{apiKey, baseURL}
)

// registry lists every provider in the SDK.
var registry = []*providerDef{
	{
		Name: "exa", Label: "Exa", KeyURL: "https://dashboard.exa.ai/api-keys",
		Fields: keyed, New: func(c conf) any { return exa.New(c.sdk()) },
	},
	{
		Name: "tavily", Label: "Tavily", KeyURL: "https://app.tavily.com",
		Fields: keyed, New: func(c conf) any { return tavily.New(c.sdk()) },
	},
	{
		Name: "parallel", Label: "Parallel", KeyURL: "https://platform.parallel.ai",
		Fields: keyed, New: func(c conf) any { return parallel.New(c.sdk()) },
	},
	{
		Name: "linkup", Label: "Linkup", KeyURL: "https://app.linkup.so",
		Fields: keyed, New: func(c conf) any { return linkup.New(c.sdk()) },
	},
	{
		Name: "tinyfish", Label: "TinyFish", KeyURL: "https://agent.tinyfish.ai/api-keys",
		Fields: keyed, New: func(c conf) any { return tinyfish.New(c.sdk()) },
	},
	{
		Name: "firecrawl", Label: "Firecrawl", KeyURL: "https://www.firecrawl.dev/app/api-keys",
		Fields: keyed, New: func(c conf) any { return firecrawl.New(c.sdk()) },
	},
	{
		Name: "valyu", Label: "Valyu", KeyURL: "https://platform.valyu.ai",
		Fields: keyed, New: func(c conf) any { return valyu.New(c.sdk()) },
	},
	{
		Name: "youcom", Label: "You.com", KeyURL: "https://you.com/platform/api-keys",
		Fields: keyed, New: func(c conf) any { return youcom.New(c.sdk()) },
	},
	{
		Name: "serper", Label: "Serper", KeyURL: "https://serper.dev/api-keys",
		Fields: keyed, New: func(c conf) any { return serper.New(c.sdk()) },
	},
	{
		Name: "jina", Label: "Jina", KeyURL: "https://jina.ai/api-dashboard",
		Fields: []field{
			{Key: "api_key", Label: "API key (optional for scrape)", Secret: true, Optional: true},
			baseURL,
		},
		New: func(c conf) any { return jina.New(c.sdk()) },
	},
	{
		Name: "olostep", Label: "Olostep", KeyURL: "https://www.olostep.com/dashboard/",
		Fields: keyed, New: func(c conf) any { return olostep.New(c.sdk()) },
	},
	{
		Name: "spider", Label: "Spider", KeyURL: "https://spider.cloud/api-keys/",
		Fields: keyed, New: func(c conf) any { return spider.New(c.sdk()) },
	},
	{
		Name: "browserbase", Label: "Browserbase", KeyURL: "https://www.browserbase.com/settings",
		Fields: keyed, New: func(c conf) any { return browserbase.New(c.sdk()) },
	},
	{
		Name: "brave", Label: "Brave", KeyURL: "https://api-dashboard.search.brave.com/app/keys",
		Fields: keyed, New: func(c conf) any { return brave.New(c.sdk()) },
	},
	{
		Name: "perplexity", Label: "Perplexity", KeyURL: "https://console.perplexity.ai/project/keys",
		Fields: keyed, New: func(c conf) any { return perplexity.New(c.sdk()) },
	},
	{
		Name: "serpapi", Label: "SerpApi", KeyURL: "https://serpapi.com/manage-api-key",
		Fields: keyed, New: func(c conf) any { return serpapi.New(c.sdk()) },
	},
	{
		Name: "searxng", Label: "SearXNG", KeyURL: "https://docs.searxng.org/admin/installation.html",
		Fields: []field{{Key: "base_url", Label: "Instance URL", Placeholder: "https://searx.example.org"}},
		New:    func(c conf) any { return searxng.New(c.sdk()) },
	},
	{
		Name: "deepseek", Label: "DeepSeek", KeyURL: "https://platform.deepseek.com/api_keys",
		Fields: keyed, New: func(c conf) any { return deepseek.New(c.sdk()) },
	},
	{
		Name: "cloudflare", Label: "Cloudflare", KeyURL: "https://dash.cloudflare.com/profile/api-tokens",
		Fields: []field{
			{Key: "account_id", Label: "Account ID", Placeholder: "e.g. 023e105f4ecef8ad9ca31a8372d0c353"},
			{Key: "api_token", Label: "API token", Secret: true},
			baseURL,
		},
		New: newCloudflare,
	},
	{
		Name: "brightdata", Label: "Bright Data", KeyURL: "https://brightdata.com/cp/setting/users",
		Fields: []field{
			apiKey,
			{Key: "serp_zone", Label: "SERP zone (for search)", Optional: true, Placeholder: "e.g. serp_api1"},
			{
				Key:         "unlocker_zone",
				Label:       "Web Unlocker zone (for scrape)",
				Optional:    true,
				Placeholder: "e.g. web_unlocker1",
			},
			baseURL,
		},
		Needs: map[string]string{"search": "serp_zone", "scrape": "unlocker_zone"},
		New:   newBrightData,
	},
}

func newCloudflare(c conf) any {
	return cloudflare.New(cloudflare.Config{
		AccountID:  c["account_id"],
		APIToken:   c["api_token"],
		BaseURL:    c["base_url"],
		HTTPClient: upstream,
	})
}

func newBrightData(c conf) any {
	return brightdata.New(brightdata.Config{
		APIKey:       c["api_key"],
		SerpZone:     c["serp_zone"],
		UnlockerZone: c["unlocker_zone"],
		BaseURL:      c["base_url"],
		HTTPClient:   upstream,
	})
}

// providerByName indexes registry.
var providerByName = map[string]*providerDef{}

func init() {
	for _, p := range registry {
		providerByName[p.Name] = p
		p.Caps = supported(p.New(conf{}))
	}
}

// supported lists the capabilities client implements.
func supported(client any) []string {
	var caps []string
	for _, c := range capabilities {
		if implements(client, c) {
			caps = append(caps, c)
		}
	}

	return caps
}

// implements reports whether client has the SDK interface for capability.
func implements(client any, capability string) bool {
	var ok bool
	switch capability {
	case "search":
		_, ok = client.(ami.Searcher)
	case "scrape":
		_, ok = client.(ami.Scraper)
	case "crawl":
		_, ok = client.(ami.Crawler)
	case "answer":
		_, ok = client.(ami.Answerer)
	case "research":
		_, ok = client.(ami.Researcher)
	}

	return ok
}

// streams reports whether client can stream capability.
func streams(client any, capability string) bool {
	var ok bool
	switch capability {
	case "answer":
		_, ok = client.(ami.AnswerStreamer)
	case "research":
		_, ok = client.(ami.ResearchStreamer)
	}

	return ok
}
