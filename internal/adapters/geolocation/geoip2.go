package geolocation

import (
	"context"
	"net/netip"
	"sync"

	"github.com/matt-riley/mjrwtf/internal/domain/geolocation"
	"github.com/oschwald/geoip2-golang/v2"
)

// geoIP2Service implements the geolocation.LookupService interface using MaxMind GeoIP2.
type geoIP2Service struct {
	mu sync.RWMutex
	db *geoip2.Reader
}

// NewGeoIP2Service creates a new GeoIP2 lookup service with the specified database path.
// Returns an error if the database cannot be opened.
func NewGeoIP2Service(databasePath string) (geolocation.LookupService, error) {
	db, err := geoip2.Open(databasePath)
	if err != nil {
		return nil, err
	}

	return &geoIP2Service{db: db}, nil
}

// LookupCountry returns the ISO 3166-1 alpha-2 country code for the given IP address.
// Returns an empty string if the lookup fails or the IP is invalid.
// This is a best-effort operation - failures result in empty string.
//
// Note: The context parameter is intentionally not used because the underlying
// geoip2-golang library does not support context-aware operations. The lookup
// is performed against a local in-memory database and is expected to be fast.
func (s *geoIP2Service) LookupCountry(_ context.Context, ipAddress string) string {
	ip, err := netip.ParseAddr(ipAddress)
	if err != nil {
		// Invalid IP address format, return empty string
		return ""
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return ""
	}
	record, err := s.db.Country(ip)
	if err != nil {
		// Lookup failed, return empty string (best effort)
		return ""
	}

	return record.Country.ISOCode
}

// Close releases the GeoIP2 database resources.
func (s *geoIP2Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}
