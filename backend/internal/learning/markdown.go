package learning

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var markdown = goldmark.New(
	goldmark.WithExtensions(extension.Strikethrough, extension.Table),
)

var allowedMarkdownElements = map[string]bool{
	"a": true, "blockquote": true, "br": true, "code": true, "del": true,
	"em": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"hr": true, "li": true, "ol": true, "p": true, "pre": true,
	"strong": true, "ul": true, "table": true, "thead": true,
	"tbody": true, "tr": true, "th": true, "td": true,
}

func renderMarkdown(source string) (string, error) {
	var rendered bytes.Buffer
	if err := markdown.Convert([]byte(source), &rendered); err != nil {
		return "", fmt.Errorf("convert markdown: %w", err)
	}

	contextNode := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(rendered.String()), contextNode)
	if err != nil {
		return "", fmt.Errorf("parse rendered markdown: %w", err)
	}
	for _, node := range nodes {
		sanitizeMarkdownNode(node)
	}

	var sanitized bytes.Buffer
	for _, node := range nodes {
		if err := html.Render(&sanitized, node); err != nil {
			return "", fmt.Errorf("serialize rendered markdown: %w", err)
		}
	}
	return sanitized.String(), nil
}

// RenderMarkdown returns the same allowlisted HTML used by lesson content and project READMEs.
func RenderMarkdown(source string) (string, error) {
	return renderMarkdown(source)
}

func sanitizeMarkdownNode(node *html.Node) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		sanitizeMarkdownNode(child)
	}
	if node.Type != html.ElementNode {
		return
	}
	if !allowedMarkdownElements[node.Data] {
		node.Type = html.TextNode
		node.Data = ""
		node.Attr = nil
		return
	}

	attributes := make([]html.Attribute, 0, 2)
	if node.Data == "a" {
		for _, attribute := range node.Attr {
			if attribute.Key == "href" && safeMarkdownURL(attribute.Val) {
				attributes = append(attributes, html.Attribute{Key: "href", Val: attribute.Val})
			}
		}
		attributes = append(attributes, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
	}
	node.Attr = attributes
}

func safeMarkdownURL(value string) bool {
	value = strings.TrimSpace(value)
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	if parsed.Scheme == "" {
		return !strings.HasPrefix(value, "//")
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https" || parsed.Scheme == "mailto"
}
