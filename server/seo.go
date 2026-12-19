package main

import (
	"html"
	"strings"
)

type page struct {
	path   string
	title  string
	desc   string
	index  bool // allowed in search results
	status int
}

const siteName = "Addaly"
const homeDesc = "Addaly is a free anonymous text chat. Meet a random stranger in seconds. No account, no history, and every chat is deleted when you leave."

var pages = []page{
	{"/", "Addaly: Anonymous Random Chat With Strangers", homeDesc, true, 200},
	{"/chat", "Start Chatting | Addaly", "Start an anonymous text chat with a random person. No account needed.", false, 200},
	{"/rules", "Chat Rules | Addaly", "The simple rules for chatting on Addaly. Be kind, stay safe and keep chats clean.", true, 200},
	{"/privacy", "Privacy Policy | Addaly", "How Addaly handles your data. No accounts, no saved chats and minimal technical logs.", true, 200},
	{"/terms", "Terms of Use | Addaly", "The terms for using Addaly, a free anonymous random text chat.", true, 200},
	{"/contact", "Contact | Addaly", "Contact the Addaly team for support, reports and feedback.", true, 200},
}

var notFoundPage = page{"", "Page not found | Addaly", "This page does not exist.", false, 404}
var adminPage = page{"", "Admin | Addaly", "Admin panel.", false, 200}

func lookupPage(p string) page {
	if p == "/admin" || strings.HasPrefix(p, "/admin/") {
		return adminPage
	}
	p = strings.TrimRight(p, "/")
	if p == "" {
		p = "/"
	}
	for _, pg := range pages {
		if pg.path == p {
			return pg
		}
	}
	return notFoundPage
}

// head builds the SEO tags that replace the <!--seo--> marker in index.html.
func (pg page) head(site, reqPath string) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString("<title>" + e(pg.title) + "</title>\n")
	b.WriteString(`    <meta name="description" content="` + e(pg.desc) + `" />` + "\n")
	if !pg.index {
		b.WriteString(`    <meta name="robots" content="noindex, nofollow" />` + "\n")
		return b.String()
	}
	url := site + pg.path
	if pg.path == "/" {
		url = site + "/"
	}
	b.WriteString(`    <meta name="robots" content="index, follow, max-image-preview:large" />` + "\n")
	b.WriteString(`    <link rel="canonical" href="` + e(url) + `" />` + "\n")
	b.WriteString(`    <meta property="og:type" content="website" />` + "\n")
	b.WriteString(`    <meta property="og:site_name" content="` + siteName + `" />` + "\n")
	b.WriteString(`    <meta property="og:title" content="` + e(pg.title) + `" />` + "\n")
	b.WriteString(`    <meta property="og:description" content="` + e(pg.desc) + `" />` + "\n")
	b.WriteString(`    <meta property="og:url" content="` + e(url) + `" />` + "\n")
	b.WriteString(`    <meta property="og:image" content="` + e(site) + `/og.png" />` + "\n")
	b.WriteString(`    <meta property="og:image:width" content="1200" />` + "\n")
	b.WriteString(`    <meta property="og:image:height" content="630" />` + "\n")
	b.WriteString(`    <meta property="og:image:alt" content="Addaly. Talk to a stranger. Leave no trace." />` + "\n")
	b.WriteString(`    <meta name="twitter:card" content="summary_large_image" />` + "\n")
	b.WriteString(`    <meta name="twitter:title" content="` + e(pg.title) + `" />` + "\n")
	b.WriteString(`    <meta name="twitter:description" content="` + e(pg.desc) + `" />` + "\n")
	b.WriteString(`    <meta name="twitter:image" content="` + e(site) + `/og.png" />` + "\n")
	if pg.path == "/" {
		b.WriteString(`    <script type="application/ld+json">{"@context":"https://schema.org","@graph":[` +
			`{"@type":"WebSite","name":"Addaly","url":"` + site + `/","description":"` + homeDesc + `","inLanguage":"en"},` +
			`{"@type":"WebApplication","name":"Addaly","url":"` + site + `/","applicationCategory":"SocialNetworkingApplication","operatingSystem":"Any","browserRequirements":"Requires JavaScript","offers":{"@type":"Offer","price":"0","priceCurrency":"USD"}}]}</script>` + "\n")
	}
	return b.String()
}

func robotsTxt(site string) string {
	return "User-agent: *\nDisallow: /admin\nDisallow: /api/\nDisallow: /ws\nAllow: /\n\nSitemap: " + site + "/sitemap.xml\n"
}

func sitemapXML(site string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, pg := range pages {
		if !pg.index {
			continue
		}
		pr := "0.5"
		if pg.path == "/" {
			pr = "1.0"
		}
		b.WriteString("  <url><loc>" + html.EscapeString(site+pg.path) + "</loc><priority>" + pr + "</priority></url>\n")
	}
	b.WriteString("</urlset>\n")
	return b.String()
}
