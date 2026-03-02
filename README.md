# Naukri Go Scraper

Fast Go version of the Naukri scraper. Uses chromedp to listen for the site's job API network responses and appends parsed jobs to `naukari_jobs.csv`.

Quick start:

1. Ensure Go is installed (>= 1.20).
2. From this directory run:

```bash
go mod tidy
go run naukari.go -- golang developer
```

Or build:

```bash
go build -o naukari.exe naukari.go
./naukari.exe -- golang developer
```

The program writes/updates `naukari_jobs.csv` in the same folder.

## Google Maps Structured Extractor

This executable calls the same Google Maps endpoint shape (`tbm=map` + `pb`) and returns structured place JSON.

Build:

```bash
go build -o maps_structured.exe maps_structured.go
```

Run with query + cookie:

```bash
maps_structured.exe -q "it company in bareilly" -cookie "<full cookie string from your curl>"
```

Interactive query mode:

```bash
maps_structured.exe -cookie "<full cookie string from your curl>"
```

Output fields include: `name`, `place_id`, `rating`, `reviews`, `website`, `phone`, `address`, `latitude`, `longitude`, `categories`, `status`.
# google_maps
