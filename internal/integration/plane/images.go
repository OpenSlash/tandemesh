package plane

import (
	"regexp"
	"strings"
)

// Plane's stripped text drops images. The new editor stores one as an
// <image-component> whose src is an asset id, older content as <img>.
var (
	imageComponent = regexp.MustCompile(`(?is)<image-component\b[^>]*?\bsrc\s*=\s*"([^"]*)"[^>]*>(?:\s*</image-component>)?`)
	imageTag       = regexp.MustCompile(`(?is)<img\b[^>]*?\bsrc\s*=\s*"([^"]*)"[^>]*>`)
)

// richText is the text of a Plane description or comment. When the HTML
// holds images it is read from the HTML, with each image kept as a Markdown
// image: a full http(s) URL as it is, anything else, which needs a Plane
// sign-in, as an asset: link the panel shows as a pointer to the original.
func richText(stripped, htmlText string) string {
	if !imageComponent.MatchString(htmlText) && !imageTag.MatchString(htmlText) {
		if stripped != "" {
			return stripped
		}
		return stripHTML(htmlText)
	}
	keep := func(re *regexp.Regexp) func(string) string {
		return func(tag string) string {
			src := strings.TrimSpace(re.FindStringSubmatch(tag)[1])
			if !strings.HasPrefix(src, "https://") && !strings.HasPrefix(src, "http://") {
				src = "asset:" + src
			}
			return "<p>![image](" + src + ")</p>"
		}
	}
	htmlText = imageComponent.ReplaceAllStringFunc(htmlText, keep(imageComponent))
	htmlText = imageTag.ReplaceAllStringFunc(htmlText, keep(imageTag))
	return stripHTML(htmlText)
}
