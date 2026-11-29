package httpx

import neturl "net/url"

// DefaultCrawlLimit caps crawls when CrawlRequest.Limit is 0. Provider
// defaults run from 10 pages to unlimited, so the SDK picks one safe value.
const DefaultCrawlLimit = 50

// CrawlLimit returns n, or DefaultCrawlLimit when n is 0 or less.
func CrawlLimit(n int) int {
	if n <= 0 {
		return DefaultCrawlLimit
	}

	return n
}

// Rebase points a provider's absolute "next page" URL at base, so pagination
// goes through the same host (or proxy, or test server) as every other call.
func Rebase(base, next string) string {
	u, err := neturl.Parse(next)
	if err != nil || u.Host == "" {
		return next
	}

	return base + u.RequestURI()
}
