package dnsprovider

import "github.com/ownlabs-dev/dnsprovider/internal/rdata"

// QuoteTXT turns text into a TXT value: quoted, with quotes, backslashes
// and non-ASCII bytes escaped, and split into strings of at most 255 bytes,
// as long DKIM keys need. Several texts become several strings.
//
//	QuoteTXT("v=spf1 mx -all") == `"v=spf1 mx -all"`
func QuoteTXT(text ...string) string { return rdata.QuoteTXT(text) }

// TXTStrings returns the unescaped strings of a TXT value. Receivers of
// SPF, DKIM and DMARC records join them without spaces.
func TXTStrings(value string) ([]string, error) { return rdata.Strings(value) }
