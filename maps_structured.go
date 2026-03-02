package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	mapsEndpoint = "https://www.google.com/search"
	// Kept from your captured request; query values are injected dynamically.
	mapsPB = "!4m12!1m3!1d111918.17521765044!2d79.36668110486329!3d28.354059158550104!2m3!1f0!2f0!3f0!3m2!1i749!2i765!4f13.1!7i20!10b1!12m26!1m5!18b1!30b1!31m1!1b1!34e1!2m4!5m1!6e2!20e3!39b1!10b1!12b1!13b1!16b1!17m1!3e1!20m4!5e2!6b1!8b1!14b1!46m1!1b0!96b1!99b1!19m4!2m3!1i360!2i120!4i8!20m65!2m2!1i203!2i100!3m2!2i4!5b1!6m6!1m2!1i86!2i86!1m2!1i408!2i240!7m33!1m3!1e1!2b0!3e3!1m3!1e2!2b1!3e2!1m3!1e2!2b0!3e3!1m3!1e8!2b0!3e3!1m3!1e10!2b0!3e3!1m3!1e10!2b1!3e2!1m3!1e10!2b0!3e4!1m3!1e9!2b1!3e2!2b1!9b0!15m16!1m7!1m2!1m1!1e2!2m2!1i195!2i195!3i20!1m7!1m2!1m1!1e2!2m2!1i195!2i195!3i20!22m6!1sRSulacPbIMeNseMP_t7T8AU%3A4!2s1i%3A0%2Ct%3A11887%2Cp%3ARSulacPbIMeNseMP_t7T8AU%3A4!7e81!12e3!17sRSulacPbIMeNseMP_t7T8AU%3A383!18e15!24m112!1m30!13m9!2b1!3b1!4b1!6i1!8b1!9b1!14b1!20b1!25b1!18m19!3b1!4b1!5b1!6b1!9b1!13b1!14b1!17b1!20b1!21b1!22b1!27m1!1b0!28b0!32b1!33m1!1b1!34b1!36e2!10m1!8e3!11m1!3e1!14m1!3b0!17b1!20m2!1e3!1e6!24b1!25b1!26b1!27b1!29b1!30m1!2b1!36b1!37b1!39m3!2m2!2i1!3i1!43b1!52b1!54m1!1b1!55b1!56m1!1b1!61m2!1m1!1e1!65m5!3m4!1m3!1m2!1i224!2i298!72m22!1m8!2b1!5b1!7b1!12m4!1b1!2b1!4m1!1e1!4b1!8m10!1m6!4m1!1e1!4m1!1e3!4m1!1e4!3sother_user_google_review_posts__and__hotel_and_vr_partner_review_posts!6m1!1e1!9b1!89b1!90m2!1m1!1e2!98m3!1b1!2b1!3b1!103b1!113b1!114m3!1b1!2m1!1b1!117b1!122m1!1b1!126b1!127b1!26m4!2m3!1i80!2i92!4i8!30m0!34m19!2b1!3b1!4b1!6b1!8m6!1b1!3b1!4b1!5b1!6b1!7b1!9b1!12b1!14b1!20b1!23b1!25b1!26b1!31b1!37m1!1e81!42b1!47m0!49m10!3b1!6m2!1b1!2b1!7m2!1e3!2b1!8b1!9b1!10e2!50m4!2e2!3m2!1b1!3b1!67m5!7b1!10b1!14b1!15m1!1b0!69i768!77b1"
)

var (
	placeIDRegex  = regexp.MustCompile(`^ChI[0-9A-Za-z_-]{8,}$`)
	phoneRegex    = regexp.MustCompile(`\+?\d[\d\s\-()]{6,}`)
	tenDigitRegex = regexp.MustCompile(`\d{10}`)
)

type structuredCard struct {
	Name    string
	Address string
	Phone   string
	Website string
}

var structuredCards map[string]structuredCard

type Place struct {
	Name       string   `json:"name,omitempty"`
	PlaceID    string   `json:"place_id,omitempty"`
	Rating     float64  `json:"rating,omitempty"`
	Reviews    int      `json:"reviews,omitempty"`
	Website    string   `json:"website,omitempty"`
	Phone      string   `json:"phone,omitempty"`
	Address    string   `json:"address,omitempty"`
	Latitude   float64  `json:"latitude,omitempty"`
	Longitude  float64  `json:"longitude,omitempty"`
	Categories []string `json:"categories,omitempty"`
	Status     string   `json:"status,omitempty"`
}

type Output struct {
	Query       string  `json:"query"`
	RetrievedAt string  `json:"retrieved_at"`
	ResultCount int     `json:"result_count"`
	Places      []Place `json:"places"`
}

func main() {
	queryFlag := flag.String("q", "", "Search query, e.g. 'it company in bareilly'")
	timeoutSec := flag.Int("timeout", 30, "HTTP timeout in seconds")
	dumpPath := flag.String("dump", "", "File path to write the raw response (debug)")
	flag.Parse()

	query := strings.TrimSpace(*queryFlag)
	if query == "" {
		fmt.Print("Enter query: ")
		in := bufio.NewReader(os.Stdin)
		line, _ := in.ReadString('\n')
		query = strings.TrimSpace(line)
	}
	if query == "" {
		fmt.Fprintln(os.Stderr, "query is required")
		os.Exit(1)
	}

	// Hardcoded cookie value
	cookie := "__Secure-BUCKET=CKMH; SEARCH_SAMESITE=CgQI-58B; HSID=AhSPIlMQTeSkArMac; SSID=AeE-YFiB0RxSAI40a; APISID=-cVPD-LLtoIkfil6/Atav8l1gevI_URmcy; SAPISID=76jjlwON69vzeJgx/ApSYnVp5jr9zj_5SP; __Secure-1PAPISID=76jjlwON69vzeJgx/ApSYnVp5jr9zj_5SP; __Secure-3PAPISID=76jjlwON69vzeJgx/ApSYnVp5jr9zj_5SP; __Secure-ENID=31.SE=YBE-tES_o4qeFeMHnMU3i4Wsme7egNZm9usHnWUygrDMNV5coE07-DQ51Noglv5Pa7Gk7arlbSvy54m5F-5I70ahhNQ2P2wzYTXvi-g4qknpydbTS81BZii1xZcAfrv-W-ktah_bUvQCh54UHSh-HKSsly_qNlc8fyBACYmhbQlEe8klEVcLAlMNyT16MPKM7xav79LvqI9e1BjlV3NcWkZ2PacdHj1zR6lpvsOXc06MrIpFjD6ki_50xF9MdEb6AJQWP7UgRHyXeod1_U8dc-Eo7EEuWgWKBjOevuIEkNI93PecLT6uDStLXuA-Ah0lb9lOqI8f91vWH2js0CrQwmarhnmLyooFPbyRhPqIQumftj6rSUR9aGI3hlt5GcouGaDnP5NZXg; SID=g.a0007AiAoJdymgQvNOFzViCYWaaYhQgRkHbTlwmLfRfZY1uCxpsnxH0qx_EyX1h841zXN1P12QACgYKAVoSARcSFQHGX2MiP7F5Qzs4pu1x0mm4tAWusRoVAUF8yKoBQ6edvs7b2S8zmKzvGeH50076; __Secure-1PSID=g.a0007AiAoJdymgQvNOFzViCYWaaYhQgRkHbTlwmLfRfZY1uCxpsnsS72CzkiGDlk9njotnSiqQACgYKAWkSARcSFQHGX2MiJJy92BlatMDbJIfe9Ykt2BoVAUF8yKqthN6EKYsjz2PnpaHhE8sU0076; __Secure-3PSID=g.a0007AiAoJdymgQvNOFzViCYWaaYhQgRkHbTlwmLfRfZY1uCxpsnd8T7zNAF7DFzvG2xtRiPtwACgYKAd4SARcSFQHGX2MiGlItTzvT2npTJgUK65gTCxoVAUF8yKrAd24o-rSpgDBMl7h2Frx00076; AEC=AaJma5s_eEv299cucnr8sUS91LSZGF8_Cc1kAAAtu6Um8f62LemELXIgAHk; NID=529=WV-BNlqCWX9Zrhgao6wlmh7ts8A8caCAZQmPdi9ujvrsChOjJrhbfgeNezYgZJIALFWF1Z0sONAA2phmPKc7ds-oTAgLmj9NxSKWoBb2HZRXpqkdsDyBzeuRRZ4KYGMtXg8qKC8g5zdXFu36jQXWmOSPgqTb7-dGt8rFOiBenLK2r_lM4uoJf7miwdvkcFRLswA07kjcdMGwBEbOsS8rgJ3qExzG-Y687cmyca3HSqpnUb4XKD7nhhfSusd0fRUpeKuLJJn7llcGeW-zqtuLY6ZIrMfJtmpzfDGUphPd0sRtF8NI6UEEBkYdQi5FSJDUkwQ9XsynpMxQ14S-l2XLo6AqS54wSCE0o4uxCj8ydjngeb3d7oh_1ApTewQQ295IGu0lAwLh_PpYPV4qZtRDOurj1oT9i8Atv1ojaUktrQNnHlMBDGrCudRZq6-GBCRf_dZrOB4EnfCJ0GDNqn8jxfezovGnRlJJ9UNzJ7lGE8uM5gvQhv-zA408XBOmQI7m6crGk10RMQs9VWBF-gAJ7_sPLapIExAmIEFmgZmIX8DY1gyEwO6aGBBYB5MggYjim1G5xTpzunoeHfqrSTydAWCeRF-rEP_JoZzLY0a6Q9FZvYoGGv8hNFRWnW4Tjf4PGVO-mEuY1FYO0Ul_5IGu8b4L6tgUWoJsCraA-vHwy8R-OX38cym5y7fGS6izD6iifwjwTb1nrKjv9xtlETV7e3kFhijsaXmZjaqeGlXko0wI2yJVRUts-9yaEurRbckw-28xImW5hJymzP4xs-1JPVaovtXqgm3ABfttPGgkxZm2B4fsdRvx-U6KtlnLJDXtwhEX4YfsV6pv7N9ADNWS0ApyrLN2YtkuVI8GGxNDe_eJiCSqcDVeQRLGLcKKTy3wOnskvhOlEWVulY4bbd_cklFPfGicm1n5ROaUQJ9LiEPqk9tM3ptVlbJTJCGpSty8hJZlGV54yvliQBPkWbR8kCDAJdm0uqGt977pY9xT9IGcWvm0gXd_wiquU9L52EMWyzHYGicgDFX93zLogDFxRPfWqB8pnLIhGniW9t-ibJaXQ3ZOR7eQEQ; DV=4-PXON_X4g9l0KXi2U5DAWJhNRDTyhktVbcxKQalWAIAAPCYhXNegFgG_gAAAPCSFA-qpoSSRgAAAJqRZTKYl-jiFAAAAB71NcqXBrmQBQAAAA; UULE=j+WzEsMTIsMTc3MjQzMjIwNDEwMDAwMCxudWxsLFszMDA3MTQwMDAsNzgyNjMxMDAwXSxudWxsLDUwMDAwMDAwLG51bGwsNl0=; __Secure-1PSIDTS=sidts-CjIBBj1CYsC_kmuWZ2uaexxHuA12qEvex0GUr8iOu8KIT8hZIziAHYoQ-EdiktA58b9JTBAA; __Secure-3PSIDTS=sidts-CjIBBj1CYsC_kmuWZ2uaexxHuA12qEvex0GUr8iOu8KIT8hZIziAHYoQ-EdiktA58b9JTBAA; SIDCC=AKEyXzUhj_scHRv9cPVjlE5_mdPPDvf1xa0DrZ4enw1ffrQdOK_u-DPhJepyNQKgFuUJ-ImSsn8; __Secure-1PSIDCC=AKEyXzUkRwGOEuyMWH1eIdnQSJeOp7incOfXlUMCBw0mH8yocrdCFjA04wsr_S3HA64d69L-VE9_; __Secure-3PSIDCC=AKEyXzX6nn6ZazZWLi52F4hmIDNWo0cobPS1U7AwbnscwmDJ5ZxCcrnjD6fttLWuG0gJQgSJYXKZ"

	raw, err := fetchMapsPayload(query, cookie, time.Duration(*timeoutSec)*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, "request failed:", err)
		os.Exit(1)
	}
	if *dumpPath != "" {
		if err := os.WriteFile(*dumpPath, raw, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "failed to dump payload:", err)
		}
	}

	root, err := parsePayload(raw)
	if err != nil {
		fmt.Fprintln(os.Stderr, "parse failed:", err)
		os.Exit(1)
	}
	structuredCards = buildStructuredCards(root)

	places := extractPlaces(root)
	out := Output{
		Query:       query,
		RetrievedAt: time.Now().UTC().Format(time.RFC3339),
		ResultCount: len(places),
		Places:      places,
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

func fetchMapsPayload(query, cookie string, timeout time.Duration) ([]byte, error) {
	u, err := url.Parse(mapsEndpoint)
	if err != nil {
		return nil, err
	}

	v := u.Query()
	v.Set("tbm", "map")
	v.Set("authuser", "0")
	v.Set("hl", "en")
	v.Set("gl", "in")
	v.Set("pb", mapsPB)
	v.Set("q", query)
	v.Set("oq", query)
	v.Set("tch", "1")
	v.Set("ech", "4")
	v.Set("psi", "RSulacPbIMeNseMP_t7T8AU.1772432200870.1")
	u.RawQuery = v.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("accept", "*/*")
	req.Header.Set("accept-language", "en-GB,en-US;q=0.9,en;q=0.8")
	req.Header.Set("available-dictionary", ":z75bhC5Oc+ga2vfm1dqAdEQcX4xIehqrAlrF5DsptWE=:")
	req.Header.Set("cookie", cookie)
	req.Header.Set("downlink", "9.3")
	req.Header.Set("priority", "u=1, i")
	req.Header.Set("referer", "https://www.google.com/")
	req.Header.Set("rtt", "0")
	req.Header.Set("sec-ch-ua", `"Not:A-Brand";v="99", "Google Chrome";v="145", "Chromium";v="145"`)
	req.Header.Set("sec-ch-ua-mobile", "?0")
	req.Header.Set("sec-ch-ua-platform", `"Windows"`)
	req.Header.Set("sec-fetch-dest", "empty")
	req.Header.Set("sec-fetch-mode", "cors")
	req.Header.Set("sec-fetch-site", "same-origin")
	req.Header.Set("user-agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/145.0.0.0 Safari/537.36")
	req.Header.Set("x-browser-channel", "stable")
	req.Header.Set("x-browser-copyright", "Copyright 2026 Google LLC. All Rights reserved.")
	req.Header.Set("x-browser-validation", "JmUDa+WXIcEmBPOq9TTt1Hr7mMI=")
	req.Header.Set("x-browser-year", "2026")
	req.Header.Set("x-client-data", "CIS2yQEIpbbJAQipncoBCLCMywEIlKHLAQiFoM0BCJqszwEI1a3PAQjGr88BCLSwzwEInbHPAQilss8BCK6yzwEIgrTPAQ==")
	req.Header.Set("x-maps-diversion-context-bin", "CAE=")

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}

func parsePayload(raw []byte) (any, error) {
	s := strings.TrimSpace(string(raw))
	idx := strings.Index(s, "[[")
	if idx < 0 {
		return nil, errors.New("maps payload marker not found")
	}
	s = s[idx:]
	s = strings.ReplaceAll(s, "\\\"", "\"")
	s = strings.ReplaceAll(s, "\\\\", "\\")

	dec := json.NewDecoder(strings.NewReader(s))
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	return root, nil
}

func buildStructuredCards(root any) map[string]structuredCard {
	cards := make(map[string]structuredCard)
	containers := findCardContainers(root)
	if len(containers) == 0 {
		return cards
	}

	best := containers[0]
	for _, c := range containers[1:] {
		if len(c) > len(best) {
			best = c
		}
	}

	for _, entry := range best {
		elem, ok := entry.([]any)
		if !ok || len(elem) < 2 {
			continue
		}
		info := asSlice(elem[1])
		if len(info) == 0 {
			continue
		}
		pid := findPlaceID(info)
		if pid == "" {
			continue
		}
		name := safeStringAt(info, 11)
		if name == "" {
			name = safeStringAt(info, 12)
		}
		address := safeStringAt(info, 18)
		if address == "" {
			address = safeStringAt(info, 14)
		}
		phone := findPhoneInInfo(info)
		website := findWebsiteInInfo(info)
		cards[pid] = structuredCard{Name: name, Address: address, Phone: phone, Website: website}
	}
	return cards
}

func findCardContainers(root any) [][]any {
	var containers [][]any
	walkAny(root, func(n any) {
		arr := asSlice(n)
		if len(arr) == 0 {
			return
		}
		valid := true
		for _, item := range arr {
			entry, ok := item.([]any)
			if !ok || len(entry) < 2 {
				valid = false
				break
			}
			if asSlice(entry[1]) == nil {
				valid = false
				break
			}
		}
		if valid {
			containers = append(containers, arr)
		}
	})
	return containers
}

func safeStringAt(arr []any, index int) string {
	if index < 0 || index >= len(arr) {
		return ""
	}
	return asString(arr[index])
}

func extractPlaces(root any) []Place {
	out := make([]Place, 0)
	seen := make(map[string]struct{})

	walkAny(root, func(n any) {
		arr, ok := n.([]any)
		if !ok || len(arr) < 8 {
			return
		}

		placeID := findPlaceID(arr)
		if placeID == "" {
			return
		}

		p := parsePlaceArray(arr, placeID)
		key := strings.TrimSpace(p.PlaceID)
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(p.Name + "|" + p.Address))
		}
		if key == "|" || key == "" {
			return
		}
		if _, ok := seen[key]; ok {
			return
		}

		if p.Name == "" && p.Address == "" {
			return
		}

		seen[key] = struct{}{}
		out = append(out, p)
	})

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rating == out[j].Rating {
			return out[i].Reviews > out[j].Reviews
		}
		return out[i].Rating > out[j].Rating
	})

	return out
}

func parsePlaceArray(arr []any, placeID string) Place {
	p := Place{PlaceID: placeID}

	if info, ok := structuredCards[placeID]; ok {
		if info.Name != "" {
			p.Name = info.Name
		}
		if info.Address != "" {
			p.Address = info.Address
		}
		if info.Phone != "" {
			p.Phone = info.Phone
		}
		if info.Website != "" {
			p.Website = info.Website
		}
	}

	// Common dense-card layout detected in the sample payload.
	if len(arr) > 8 && p.Name == "" {
		p.Name = asString(arr[8])
	}
	if len(arr) > 14 && p.Address == "" {
		p.Address = asString(arr[14])
	}
	if len(arr) > 10 {
		p.Categories = asStringSlice(arr[10])
	}
	if len(arr) > 5 {
		if ws := asSlice(arr[5]); len(ws) > 0 {
			p.Website = asString(ws[0])
		}
	}
	if p.Website == "" {
		p.Website = findWebsiteInInfo(arr)
	}
	if len(arr) > 6 {
		if ll := asSlice(arr[6]); len(ll) >= 4 {
			p.Latitude = asFloat(ll[2])
			p.Longitude = asFloat(ll[3])
		}
	}
	if len(arr) > 4 {
		if r := asSlice(arr[4]); len(r) >= 9 {
			p.Rating = asFloat(r[7])
			p.Reviews = int(asFloat(r[8]))
		}
	}

	// Fallback extraction from all nested nodes.
	if p.Phone == "" || p.Status == "" || p.Name == "" || p.Address == "" {
		bestName := ""
		bestNameScore := 0
		bestAddress := ""
		bestAddressScore := 0
		walkAny(arr, func(n any) {
			switch v := n.(type) {
			case string:
				if p.Phone == "" && phoneRegex.MatchString(v) {
					p.Phone = strings.TrimSpace(v)
				}
				if p.Status == "" && (strings.Contains(v, "Open") || strings.Contains(v, "Closed")) {
					p.Status = v
				}
				if score := businessNameScore(v); score > bestNameScore {
					bestNameScore = score
					bestName = v
				}
				if score := addressScore(v); score > bestAddressScore {
					bestAddressScore = score
					bestAddress = v
				}
				if p.Website == "" && isLikelyWebsite(v) {
					p.Website = strings.TrimSpace(v)
				}
			}
		})
		if p.Name == "" && bestName != "" {
			p.Name = bestName
		}
		if p.Address == "" && bestAddress != "" {
			p.Address = bestAddress
		}
	}

	return p
}

func findPlaceID(arr []any) string {
	var found string
	walkAny(arr, func(n any) {
		if found != "" {
			return
		}
		if s, ok := n.(string); ok && placeIDRegex.MatchString(strings.TrimSpace(s)) {
			found = strings.TrimSpace(s)
		}
	})
	return found
}

func findPhoneInInfo(info []any) string {
	if digits := findTelDigits(info); digits != "" {
		return digits
	}
	var fallback string
	walkAny(info, func(n any) {
		if fallback != "" {
			return
		}
		s, ok := n.(string)
		if !ok {
			return
		}
		if match := tenDigitRegex.FindString(digitsOnly(s)); match != "" {
			fallback = match
		}
	})
	return fallback
}

func findTelDigits(info []any) string {
	var digits string
	walkAny(info, func(n any) {
		if digits != "" {
			return
		}
		s, ok := n.(string)
		if !ok {
			return
		}
		trimmed := strings.TrimSpace(s)
		if strings.HasPrefix(strings.ToLower(trimmed), "tel:") {
			digits = extractNearestTenDigits(trimmed[4:])
		}
	})
	return digits
}

func extractNearestTenDigits(raw string) string {
	ds := digitsOnly(raw)
	if len(ds) < 10 {
		return ""
	}
	return ds[:10]
}

func digitsOnly(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if '0' <= r && r <= '9' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func findWebsiteInInfo(info []any) string {
	var site string
	walkAny(info, func(n any) {
		if site != "" {
			return
		}
		s, ok := n.(string)
		if !ok {
			return
		}
		trimmed := strings.TrimSpace(s)
		if isLikelyWebsite(trimmed) {
			site = trimmed
		}
	})
	return site
}

func isLikelyWebsite(raw string) bool {
	lower := strings.ToLower(raw)
	if !(strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")) {
		return false
	}
	skip := []string{
		"google.com/maps",
		"googleusercontent.com",
		"google.com/search",
		"maps.app.goo.gl",
		"search.google.com/local",
		"business.google.com",
	}
	for _, term := range skip {
		if strings.Contains(lower, term) {
			return false
		}
	}
	return true
}

func walkAny(v any, fn func(any)) {
	fn(v)
	switch t := v.(type) {
	case []any:
		for _, it := range t {
			walkAny(it, fn)
		}
	case map[string]any:
		for _, it := range t {
			walkAny(it, fn)
		}
	}
}

func asSlice(v any) []any {
	if v == nil {
		return nil
	}
	if x, ok := v.([]any); ok {
		return x
	}
	return nil
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	default:
		return ""
	}
}

func asFloat(v any) float64 {
	if v == nil {
		return 0
	}
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	default:
		return 0
	}
}

func asStringSlice(v any) []string {
	items := asSlice(v)
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		s := asString(it)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func businessNameScore(s string) int {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "_") || strings.HasPrefix(s, "http") || strings.Contains(s, "googleusercontent") {
		return 0
	}

	score := 0
	if strings.Contains(s, " ") {
		score += 30
	}
	if strings.Contains(s, "-") {
		score += 10
	}
	if strings.Count(s, " ") > 1 {
		score += 5
	}
	if strings.ToLower(s) != s {
		score += 4
	}
	vowels := 0
	for _, r := range s {
		switch r {
		case 'a', 'e', 'i', 'o', 'u', 'A', 'E', 'I', 'O', 'U':
			vowels++
		}
	}
	if vowels >= 3 {
		score += 2
	}
	if len(s) >= 6 {
		score += 2
	}
	if strings.ContainsAny(s, "0123456789") {
		score -= 1
	}
	return score
}

func addressScore(s string) int {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "http") {
		return 0
	}
	lower := strings.ToLower(s)
	score := 0
	keywords := []string{"road", "colony", "street", "bareilly", "civil lines", "uttar pradesh", "india", "garden", "nagar"}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			score += 5
		}
	}
	if strings.ContainsAny(s, "0123456789") {
		score += 3
	}
	if strings.Contains(s, ",") {
		score += 2
	}
	if strings.Contains(s, " ") {
		score += 1
	}
	return score
}
