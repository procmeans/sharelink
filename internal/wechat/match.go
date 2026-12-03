// Package wechat resolves public WeChat Channels video shares.
package wechat

import "regexp"

var shortLink = regexp.MustCompile(`https://weixin\.qq\.com/sph/([A-Za-z0-9_-]+)`)

// ShortID returns the first Channels share ID in a URL or pasted share text.
func ShortID(input string) string {
	match := shortLink.FindStringSubmatch(input)
	if match == nil {
		return ""
	}
	return match[1]
}
