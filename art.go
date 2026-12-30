package main

import "github.com/egoist/mygo/ui"

func svg(w, h string, data string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="` + w + `" height="` + h + `" viewBox="0 0 ` + w + " " + h + `">` + data + `</svg>`))
}

var mark = svg("32", "32", `<path d="M2 10L16 3 30 10 16 17Z" fill="#44cfb1"/>
<path d="M2 15L16 22 30 15M2 21L16 28 30 21" stroke="currentColor" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round" fill="none"/>`)
var arrow = svg("38", "20", `<path d="M3 10H26M22 4L28 10 22 16" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" fill="none"/>`)
var shield = svg("20", "20", `<g stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round" fill="none"><path d="M10 2L17 5V10Q16 15 10 18Q4 15 3 10V5Z"/><path d="M7 10L9 12 13 8"/></g>`)
var question = svg("20", "20", `<g fill="none" stroke="currentColor" stroke-width="1.6"><circle cx="10" cy="10" r="8"/><path d="M7.6 7.7C7.6 4 14.5 5 12 8.6L10 10.5V11.7"/></g><circle cx="10" cy="14.2" r="1" fill="currentColor"/>`)

var moon = svg("20", "20", `<path d="M17.7 12.2A8 8 0 0 1 7.8 2.3a8 8 0 1 0 9.9 9.9Z" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"/>`)
var sun = svg("20", "20", `<g fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><circle cx="10" cy="10" r="3.8"/><path d="M10 1v2M10 17v2M1 10h2M17 10h2M3.6 3.6 5 5M15 15l1.4 1.4M3.6 16.4 5 15M15 5l1.4-1.4"/></g>`)

func art(color, body string) *ui.SVG {
	return svg("152", "136", `<circle cx="76" cy="68" r="59" fill="`+color+`" opacity=".055"/>
 <circle cx="76" cy="68" r="48" stroke="`+color+`" stroke-opacity=".13" fill="none"/>
 <path d="M19 42h8m-4-4v8M123 96h10m-5-5v10" fill="none" stroke="`+color+`" stroke-width="2" stroke-linecap="round" opacity=".8"/>
 <circle cx="128" cy="34" r="2.4" fill="`+color+`"/><circle cx="26" cy="99" r="2.3" fill="`+color+`" opacity=".6"/>
 `+body)
}

var fileArt = art("#54ecd0", `<defs>
<linearGradient id="page" x1="0%" y1="0%" x2="80%" y2="100%"><stop stop-color="#c2fff0"/><stop offset="1" stop-color="#32c4ad"/></linearGradient>
</defs>
<g transform="rotate(-9 75 68)">
<rect x="43" y="28" width="62" height="82" rx="9" fill="#298b88"/>
<path d="M53 24H84L106 46V96Q106 106 96 106H53Q43 106 43 96V34Q43 24 53 24" fill="url(#page)"/>
<path d="M84 24L106 46H91Q84 46 84 39Z" fill="#dffff8"/>
<g stroke="#126b68" stroke-width="3.3" stroke-linecap="round" stroke-linejoin="round" fill="none"><path d="M57 65L75 56 93 65 75 74Z" fill="#9effed"/><path d="M57 73L75 82 93 73M57 81L75 90 93 81"/></g></g>`)
var diskArt = art("#a790ff", `<defs><linearGradient id="card" x1="0%" y1="0%" x2="75%" y2="100%"><stop stop-color="#d4cbff"/><stop offset="1" stop-color="#8c75f5"/></linearGradient></defs>
<g transform="rotate(8 76 68)">
<path d="M45 52L69 28H101Q108 28 108 35V102Q108 110 100 110H52Q45 110 45 103Z" fill="#644bbd"/>
<path d="M45 48L69 24H101Q108 24 108 31V98Q108 106 100 106H52Q45 106 45 99Z" fill="url(#card)"/>
<path d="M71 31V47M80 31V43M89 31V43M98 31V47" stroke-width="5" stroke="#544896" stroke-linecap="round"/>
<rect x="52" y="56" width="49" height="39" rx="5" fill="#403676"/>
<path d="M60 66H78M60 74H88" stroke="#c6baff" stroke-width="3.5" stroke-linecap="round"/>
<rect x="86" y="83" width="9" height="6" rx="2" fill="#9985ec"/></g>`)
var boltArt = art("#ffcb71", `<defs><linearGradient id="sun" x1="20%" y1="0%" x2="77%" y2="95%"><stop stop-color="#fff0ac"/><stop offset="1" stop-color="#ffad36"/></linearGradient></defs>
<g stroke-linejoin="round" stroke-width="5"><path d="M89 28L45 80H70L62 114 107 60H82Z" stroke="#bf7838" fill="#bf7838"/>
<path d="M89 23L45 75H70L62 109 107 55H82Z" fill="url(#sun)" stroke="#ffd477"/></g>
<path d="M45 73L87 24M83 55H106" stroke="#fff2b6" stroke-width="3" stroke-linecap="round"/>`)
