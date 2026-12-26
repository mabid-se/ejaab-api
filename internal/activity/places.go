package activity

import (
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/oschwald/maxminddb-golang/v2"
)

// Places finds the approximate location of an internet address in a file on this
// server, so the address is never sent to another company.
type Places struct {
	file *maxminddb.Reader // nil: no location file, so every location is empty
}

// OpenPlaces opens the location file. Without a usable file the server still
// works, so a problem is only logged.
func OpenPlaces(path string) *Places {
	if path == "" {
		slog.Warn("LOCATION_FILE is not set: events are saved without a location")
		return &Places{}
	}
	file, err := maxminddb.Open(path)
	if err != nil {
		slog.Warn("the location file can't be read: events are saved without a location", "error", err)
		return &Places{}
	}
	return &Places{file: file}
}

// Source says from which device and approximate place a request came.
type Source struct {
	Device, Country, City pgtype.Text
	ShortIP               string
}

// SourceOf reads the source of a request. What can't be found stays empty.
func (p *Places) SourceOf(r *http.Request) Source {
	from := Source{Device: textOrEmpty(cleanDevice(r.UserAgent()))}
	// RemoteAddr is "address:port". Unmap turns an IPv4 address that is written as
	// IPv6 into a normal one.
	address, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return from
	}
	ip := address.Addr().Unmap()
	from.ShortIP = shorten(ip)

	// Go idea: p is a pointer, and a method also works on a nil pointer, as long as
	// it checks for it. So auth.Service can leave its Places out.
	if p == nil || p.file == nil {
		return from
	}
	// The tags are the names in the file.
	var place struct {
		Country struct {
			Code string `maxminddb:"iso_code"`
		} `maxminddb:"country"`
		City struct {
			Names struct {
				English string `maxminddb:"en"`
			} `maxminddb:"names"`
		} `maxminddb:"city"`
	}
	// For an unknown address, place stays empty and there is no error.
	if err := p.file.Lookup(ip).Decode(&place); err != nil {
		return from
	}
	from.Country, from.City = textOrEmpty(place.Country.Code), textOrEmpty(place.City.Names.English)
	return from
}

// shorten removes the part of an address that points to one home or phone. It
// keeps 24 of the 32 bits of an IPv4 address, and 48 of the 128 bits of IPv6.
func shorten(ip netip.Addr) string {
	keep := 24
	if ip.Is6() {
		keep = 48
	}
	network, err := ip.Prefix(keep)
	if err != nil {
		return ""
	}
	return network.Addr().String()
}

// cleanDevice keeps at most 200 characters. Postgres refuses text with broken
// characters, and a strange device must never stop a login.
//
// Go idea: a rune is one character. Turning text into runes also replaces every
// broken character with the sign �.
func cleanDevice(device string) string {
	letters := []rune(device)
	return string(letters[:min(len(letters), 200)])
}

// textOrEmpty saves "" as an empty value (NULL) in the database.
func textOrEmpty(text string) pgtype.Text {
	return pgtype.Text{String: text, Valid: text != ""}
}
