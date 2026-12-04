{{- /*
  Both outputs render from this file, so an item only has to be added here.

  Control tags start with "{{-", which removes the line break in front of them.
  A skipped block then leaves no gap in the list. When a block holds a whole
  section, keep the blank line before its heading inside the block.

  The print view reads four things: "# title", "## section", "- [ ] item",
  and plain paragraphs. Anything else shows up as literal text on the page.
  An item with no text prints as a line to write on.
  It splits the paragraph under the title on " | ".
*/ -}}
# {{ .Scaffold.trip_name }} Packing List

{{ .Computed.dates }}
{{- with .Scaffold.notes }} | {{ . }}{{ end }}

## Everyday ({{ partial "qty" (list .Computed.town_days "day") }})

- [ ] {{ partial "qty" (list .Computed.town_days "casual shirt") }}{{ if .Scaffold.flying }} (wear 1 on plane){{ end }}
- [ ] {{ max 1 (div (add .Computed.town_days 1) 2) }} jeans / casual pants{{ if .Scaffold.flying }} (wear 1 on plane){{ end }}
{{- if .Computed.working }}
- [ ] Comfy lounge pants (WFH days)
{{- end }}
- [ ] Sneakers
{{- if .Scaffold.shared_sleeping }}
- [ ] Sleeping tank top
- [ ] Sleeping shorts
{{- else }}
- [ ] Sleepwear
{{- end }}

{{- if or .Computed.backpacking .Computed.hiking }}

## Hiking{{ if .Computed.backpacking }} ({{ partial "qty" (list .Computed.trail_nights "night") }}){{ end }}

- [ ] 2 hiking shirts (synthetic/wool)
- [ ] Hiking pants or shorts
- [ ] Hiking boots / trail shoes
{{- if .Computed.backpacking }}
- [ ] Camp sandals (optional)
{{- else }}
- [ ] Daypack
- [ ] Water bottle
- [ ] Trail snacks
{{- end }}
{{- end }}

{{- if or .Computed.rain .Computed.cold .Computed.sun .Computed.backpacking .Computed.hiking }}

## Layers & Weather
{{ if or .Computed.rain .Computed.backpacking .Computed.hiking }}
- [ ] Rain jacket
{{- end }}
{{- if .Computed.freezing }}
- [ ] Winter coat
- [ ] Winter boots
{{- end }}
{{- if or (and .Computed.cold (not .Computed.freezing)) .Computed.backpacking }}
- [ ] Fleece or puffy jacket
{{- end }}
{{- if .Computed.backpacking }}
- [ ] Base layer top (sleep)
- [ ] Base layer bottom (sleep)
{{- else if .Computed.freezing }}
- [ ] Base layer top + bottom
{{- end }}
{{- if .Computed.cold }}
- [ ] Beanie
{{- end }}
{{- if .Computed.freezing }}
- [ ] Gloves / mittens
- [ ] Scarf
{{- else if .Computed.cold }}
- [ ] Light gloves
{{- end }}
{{- if .Computed.sun }}
- [ ] Sun hat
{{- end }}
{{- end }}

## Underwear & Socks

- [ ] {{ partial "qty" (list (add .Computed.town_days (min 3 .Computed.trail_nights)) "pair") }} underwear
- [ ] {{ partial "qty" (list .Computed.town_days "pair") }} regular socks
{{- if or .Computed.backpacking .Computed.hiking }}
- [ ] {{ if .Computed.backpacking }}3 pairs wool hiking socks (1 for sleeping){{ else }}2 pairs wool hiking socks{{ end }}
{{- else if .Computed.freezing }}
- [ ] 2 pairs wool socks
{{- end }}

## Essentials

- [ ] Wallet + ID
- [ ] Keys
- [ ] Phone + charger
- [ ] Battery bank
- [ ] Medications
{{- if not .Computed.backpacking }}
- [ ] Sunglasses
{{- end }}
{{- if .Scaffold.flying }}
- [ ] Headphones
{{- end }}
{{- if .Computed.working }}
- [ ] Laptop + charger
{{- end }}
{{- if .Scaffold.driving }}
- [ ] Car snacks
{{- if .Computed.cold }}
- [ ] Ice scraper and car brush
{{- end }}
{{- end }}

## Toiletries

- [ ] Toothbrush + toothpaste
- [ ] Deodorant
- [ ] Soap + shampoo
- [ ] Lip balm
{{- if and (not .Computed.backpacking) (or .Computed.sun .Computed.hiking .Computed.swimming) }}
- [ ] Sunscreen
{{- end }}
{{- if .Scaffold.shared_sleeping }}
- [ ] Ear plugs
- [ ] Eye mask
{{- end }}

{{- if .Scaffold.dog }}

## Dog

- [ ] {{ partial "qty" (list .Computed.dog_meals "dog meal") }} (2 spare)
- [ ] Food bowl + water bowl
- [ ] Water for the car ride
- [ ] Kennel
- [ ] Top sheet for bed
- [ ] Car blanket
- [ ] House blanket
- [ ] Harness + collar
- [ ] Regular leash
- [ ] Long lead
- [ ] Toys + ball
- [ ] Treats
- [ ] Medication
- [ ] Night lights + safety vest (walks)
{{- end }}

{{- if .Computed.swimming }}

## Swimming

- [ ] Swimsuit
- [ ] Towel
{{- end }}

{{- if .Computed.backpacking }}

## Shelter & Sleep

- [ ] Tent + stakes + rainfly
- [ ] Sleeping bag
- [ ] Sleeping pad
- [ ] Camp pillow (optional)

## Pack

- [ ] Backpack (40-60L)
- [ ] Rain cover / trash-bag liner

## Kitchen & Food

- [ ] Stove
- [ ] Fuel canister{{ if .Scaffold.flying }} (buy after landing){{ end }}
- [ ] Pot
- [ ] Lighter
- [ ] Spork
- [ ] Mug
- [ ] {{ partial "qty" (list .Computed.trail_nights "dinner") }}
- [ ] {{ partial "qty" (list .Computed.trail_nights "breakfast") }}
- [ ] {{ partial "qty" (list (add .Computed.trail_nights 1) "lunch") }}
- [ ] Snacks

## Water

- [ ] Filter or purification tablets
- [ ] 2-3L bottles / bladder

## Safety & Navigation

- [ ] Headlamp + extra batteries
- [ ] Map / offline trail map
- [ ] First aid kit
- [ ] Knife / multitool{{ if .Scaffold.flying }} (checked bag){{ end }}
- [ ] Sunscreen
- [ ] Sunglasses
- [ ] Bug spray

## Leave No Trace & Permits

- [ ] Trowel + toilet paper
- [ ] Zip bags for trash
{{- if .Scaffold.bear_canister }}
- [ ] Bear canister
{{- else }}
- [ ] Food bag + rope / odor-proof bag
{{- end }}
- [ ] Trailhead pass / wilderness permit
{{- end }}

{{- if or .Computed.backpacking .Computed.hiking .Scaffold.flying (not (empty .Scaffold.before_leaving)) }}

## Before You Leave
{{ if or .Computed.backpacking .Computed.hiking }}
- [ ] Download offline maps
{{- end }}
{{- if .Computed.backpacking }}
- [ ] Share the route with someone
{{- end }}
{{- if .Scaffold.flying }}
- [ ] Check in for the flight
{{- if .Computed.backpacking }}
- [ ] Trekking poles and stove go in the checked bag
{{- end }}
{{- end }}
{{- range .Scaffold.before_leaving }}
{{- with trim . }}
- [ ] {{ . }}
{{- end }}
{{- end }}
{{- end }}

{{- if .Computed.custom }}

## Custom
{{ range .Scaffold.custom_items }}
{{- with trim . }}
- [ ] {{ . }}
{{- end }}
{{- end }}
{{- range until (toInt .Scaffold.blank_rows) }}
- [ ]
{{- end }}
{{- end }}
