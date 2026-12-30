package click

import (
	"net/url"
	"strings"
	"time"
)

// Click represents a click event on a shortened URL for analytics
type Click struct {
	ID             int64
	URLID          int64
	ClickedAt      time.Time
	Referrer       string
	ReferrerDomain string
	Country        string
	UserAgent      string
}

const (
	// MaxReferrerBytes and MaxUserAgentBytes limit stored HTTP header data.
	MaxReferrerBytes  = 2048
	MaxUserAgentBytes = 512
)

// BoundHeaders limits and copies header values so queued clicks cannot retain
// arbitrarily large request strings. Invalid UTF-8 is discarded.
func BoundHeaders(referrer, userAgent string) (string, string) {
	return boundHeader(referrer, MaxReferrerBytes), boundHeader(userAgent, MaxUserAgentBytes)
}

func boundHeader(value string, limit int) string {
	if len(value) > limit {
		value = value[:limit]
	}
	return strings.Clone(strings.ToValidUTF8(value, ""))
}

// NewClick creates a new Click with validation
func NewClick(urlID int64, referrer, country, userAgent string) (*Click, error) {
	return NewClickAt(urlID, referrer, country, userAgent, time.Now())
}

// NewClickAt creates a validated click for an event observed before persistence.
func NewClickAt(urlID int64, referrer, country, userAgent string, clickedAt time.Time) (*Click, error) {
	referrer, userAgent = BoundHeaders(referrer, userAgent)
	// Normalize country code by trimming spaces
	country = strings.TrimSpace(country)

	// Extract domain from referrer URL
	referrerDomain := extractDomain(referrer)

	c := &Click{
		URLID:          urlID,
		ClickedAt:      clickedAt,
		Referrer:       referrer,
		ReferrerDomain: referrerDomain,
		Country:        country,
		UserAgent:      userAgent,
	}

	if err := c.Validate(); err != nil {
		return nil, err
	}

	return c, nil
}

// extractDomain extracts the hostname from a referrer URL.
// Returns empty string if referrer is empty or malformed.
func extractDomain(referrer string) string {
	if referrer == "" {
		return ""
	}

	// Parse the URL
	parsedURL, err := url.Parse(referrer)
	if err != nil {
		// Malformed URL, return empty string
		return ""
	}

	// Return the hostname (excluding port if present)
	// This handles http, https, and other schemes
	return parsedURL.Hostname()
}

// Validate validates the Click entity
func (c *Click) Validate() error {
	if c.URLID <= 0 {
		return ErrInvalidURLID
	}

	// Country code must be empty or exactly 2 characters (ISO 3166-1 alpha-2)
	if c.Country != "" && len(c.Country) != 2 {
		return ErrInvalidCountryCode
	}

	return nil
}
